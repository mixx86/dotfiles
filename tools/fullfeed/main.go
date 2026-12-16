// fullfeed -- newsboat filter: puts the full article text into every feed entry.
//
// In ~/.config/newsboat/urls:
//
//	"filter:/home/USER/.local/bin/fullfeed:https://hnrss.org/newest?points=200" "news"
//
// Reads RSS 2.0 or Atom on stdin, downloads each entry's link (8 in parallel,
// cached in ~/.cache/fullfeed for 14 days), extracts the main block of text and
// puts it before the original description. The feed bytes are spliced, not
// re-encoded, so namespaces and everything else stay exactly as they were.
//
// Build: go build -o ~/.local/bin/fullfeed .   (needs golang.org/x/net/html)
package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	ua       = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"
	keepDays = 14
	workers  = 8
	maxBody  = 4 << 20
	minScore = 400
)

var skipExt = []string{".pdf", ".png", ".jpg", ".jpeg", ".gif", ".mp4", ".webm", ".zip", ".tar.gz"}

// --- feed scanning ----------------------------------------------------------

// entry is one <item>/<entry>: where its body text lives in the input bytes.
type entry struct {
	link       string
	start, end int64  // RSS: byte range of the <description> text. Atom: the whole <content> element
	found      bool   // a description/content element exists
	insertAt   int64  // offset of </item> or </entry> (used when !found)
	orig       string // original description as HTML
	atom       bool
}

const atomNS = "http://www.w3.org/2005/Atom"

func scan(data []byte) ([]*entry, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity

	var out []*entry
	var cur *entry
	var xhtmlFrom int64 = -1
	var inBody, inLink bool
	var body, linkText strings.Builder
	for {
		before := d.InputOffset()
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "item", "entry":
				cur = &entry{insertAt: -1, atom: t.Name.Local == "entry"}
			case "description", "content":
				if cur == nil || cur.found {
					break
				}
				switch {
				case !cur.atom && t.Name.Local == "description":
					cur.start = d.InputOffset()
				case cur.atom && t.Name.Local == "content" && (t.Name.Space == atomNS || t.Name.Space == ""):
					cur.start = before
					for _, a := range t.Attr {
						if a.Name.Local == "type" && a.Value == "xhtml" {
							xhtmlFrom = d.InputOffset()
						}
					}
				}
				if cur.start != 0 {
					inBody, cur.found = true, true
					body.Reset()
				}
			case "link":
				if cur == nil {
					break
				}
				if cur.atom {
					rel, href := "alternate", ""
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "rel":
							rel = a.Value
						case "href":
							href = a.Value
						}
					}
					if rel == "alternate" && cur.link == "" {
						cur.link = href
					}
				} else {
					inLink = true
					linkText.Reset()
				}
			}
		case xml.CharData:
			if inBody {
				body.Write(t)
			}
			if inLink {
				linkText.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "description", "content":
				if inBody {
					inBody = false
					cur.orig = body.String()
					if cur.atom {
						if xhtmlFrom >= 0 { // xhtml content is literal markup
							cur.orig = string(data[xhtmlFrom:before])
							xhtmlFrom = -1
						}
						cur.end = d.InputOffset()
					} else {
						cur.end = before
					}
				}
			case "link":
				if inLink {
					inLink = false
					cur.link = strings.TrimSpace(linkText.String())
				}
			case "item", "entry":
				if cur != nil {
					cur.insertAt = before
					out = append(out, cur)
				}
				cur = nil
			}
		}
	}
	return out, nil
}

// --- article extraction -----------------------------------------------------

var drop = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Nav: true, atom.Header: true,
	atom.Footer: true, atom.Aside: true, atom.Form: true, atom.Svg: true, atom.Iframe: true,
	atom.Button: true, atom.Img: true, atom.Picture: true, atom.Video: true, atom.Figure: true,
	atom.Source: true,
}

var candidates = map[atom.Atom]bool{atom.Div: true, atom.Article: true, atom.Section: true, atom.Main: true, atom.Td: true}

func clean(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.CommentNode || (c.Type == html.ElementNode && drop[c.DataAtom]) {
			n.RemoveChild(c)
		} else {
			clean(c)
		}
		c = next
	}
}

func textLen(n *html.Node) int {
	if n.Type == html.TextNode {
		return len(strings.TrimSpace(n.Data))
	}
	t := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		t += textLen(c)
	}
	return t
}

func linkLen(n *html.Node) int {
	if n.Type == html.ElementNode && n.DataAtom == atom.A {
		return textLen(n)
	}
	t := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		t += linkLen(c)
	}
	return t
}

// score: text of <p> children plus loose text directly inside the block
// (sites like Phoronix write paragraphs with <br>), penalized by link density.
func score(n *html.Node) float64 {
	own := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.Type == html.TextNode:
			own += len(strings.TrimSpace(c.Data))
		case c.Type == html.ElementNode && c.DataAtom == atom.P:
			own += textLen(c)
		}
	}
	total := textLen(n)
	if total == 0 {
		return 0
	}
	density := float64(linkLen(n)) / float64(total)
	if density > 0.9 {
		density = 0.9
	}
	return float64(own) * (1 - density)
}

func absLinks(n *html.Node, base *url.URL) {
	if n.Type == html.ElementNode && n.DataAtom == atom.A {
		for i, a := range n.Attr {
			if a.Key == "href" {
				if u, err := base.Parse(a.Val); err == nil {
					n.Attr[i].Val = u.String()
				}
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		absLinks(c, base)
	}
}

func extract(r io.Reader, base *url.URL) string {
	doc, err := html.Parse(r)
	if err != nil {
		return ""
	}
	clean(doc)
	var best *html.Node
	bestScore := 0.0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && candidates[n.DataAtom] {
			if s := score(n); s > bestScore {
				best, bestScore = n, s
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if best == nil || bestScore < minScore {
		return ""
	}
	absLinks(best, base)
	var buf bytes.Buffer
	html.Render(&buf, best)
	return buf.String()
}

// --- fetching with cache ----------------------------------------------------

var (
	cacheDir string
	client   = &http.Client{Timeout: 12 * time.Second}
)

func article(link string) string {
	low := strings.ToLower(link)
	if link == "" || !strings.HasPrefix(low, "http") {
		return ""
	}
	for _, ext := range skipExt {
		if strings.HasSuffix(low, ext) {
			return ""
		}
	}
	sum := sha1.Sum([]byte(link))
	path := filepath.Join(cacheDir, hex.EncodeToString(sum[:])+".html")
	if b, err := os.ReadFile(path); err == nil {
		return string(b)
	}
	base, err := url.Parse(link)
	if err != nil {
		return ""
	}
	req, _ := http.NewRequest("GET", link, nil)
	req.Header.Set("User-Agent", ua)
	resp, err := client.Do(req)
	if err != nil {
		return "" // not cached: retried on the next reload
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "html") {
		return ""
	}
	if resp.Request != nil && resp.Request.URL != nil {
		base = resp.Request.URL // after redirects
	}
	body := extract(io.LimitReader(resp.Body, maxBody), base)
	if body == "" {
		return ""
	}
	os.WriteFile(path, []byte(body), 0o644)
	return body
}

func prune() {
	limit := time.Now().Add(-keepDays * 24 * time.Hour)
	ents, _ := os.ReadDir(cacheDir)
	for _, e := range ents {
		if info, err := e.Info(); err == nil && info.ModTime().Before(limit) {
			os.Remove(filepath.Join(cacheDir, e.Name()))
		}
	}
}

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func main() {
	home, _ := os.UserHomeDir()
	cacheDir = filepath.Join(home, ".cache", "fullfeed")
	os.MkdirAll(cacheDir, 0o755)
	prune()

	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(1)
	}
	entries, err := scan(data)
	if err != nil || len(entries) == 0 {
		os.Stdout.Write(data) // not a feed we understand: pass it through untouched
		return
	}

	bodies := make([]string, len(entries))
	var wg sync.WaitGroup
	jobs := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				bodies[i] = article(entries[i].link)
			}
		}()
	}
	for i := range entries {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	// splice from the end so earlier offsets stay valid
	out := data
	for i := len(entries) - 1; i >= 0; i-- {
		e, b := entries[i], bodies[i]
		if strings.TrimSpace(b) == "" {
			continue
		}
		text := escape(b + "<hr>" + e.orig)
		var repl []byte
		var lo, hi int64
		switch {
		case !e.found && e.atom:
			repl = []byte(`<content type="html">` + text + `</content>`)
			lo, hi = e.insertAt, e.insertAt
		case !e.found:
			repl = []byte("<description>" + text + "</description>")
			lo, hi = e.insertAt, e.insertAt
		case e.atom:
			repl = []byte(`<content type="html">` + text + `</content>`)
			lo, hi = e.start, e.end
		default:
			repl = []byte(text)
			lo, hi = e.start, e.end
		}
		next := make([]byte, 0, len(out)+len(repl))
		next = append(next, out[:lo]...)
		next = append(next, repl...)
		next = append(next, out[hi:]...)
		out = next
	}
	os.Stdout.Write(out)
}
