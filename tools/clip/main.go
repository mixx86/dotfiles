// clip -- clipboard history for Wayland (Mod+v).
//
//	wl-paste --type text --watch clip store   started by sway: saves every copy
//	clip pick                                 wofi with the history; copies the choice back
//	clip list                                 print the history (newest first)
//	clip clear                                forget everything
//
// Text only. Entries live in ~/.cache/clip (0700), one file each, at most 150.
// Copies made by password managers (KeePassXC marks them with the
// x-kde-passwordManagerHint type) are never stored.
// Build: go build -o ~/.local/bin/clip main.go
package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxEntries = 150
	maxSize    = 1 << 20 // ignore copies bigger than 1 MiB
	previewLen = 90
)

var dir string

type entry struct {
	path string
	ts   int64
	data []byte
}

// load lists the history newest first; file contents only when withData.
func load(withData bool) []entry {
	ents, _ := os.ReadDir(dir)
	var out []entry
	for _, e := range ents {
		ts, err := strconv.ParseInt(strings.SplitN(e.Name(), "-", 2)[0], 10, 64)
		if err != nil {
			continue
		}
		p := filepath.Join(dir, e.Name())
		var b []byte
		if withData {
			if b, err = os.ReadFile(p); err != nil {
				continue
			}
		}
		out = append(out, entry{p, ts, b})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ts > out[j].ts })
	return out
}

func isSecret() bool {
	out, err := exec.Command("wl-paste", "--list-types").Output()
	return err == nil && bytes.Contains(out, []byte("x-kde-passwordManagerHint"))
}

func store() {
	data, err := io.ReadAll(io.LimitReader(os.Stdin, maxSize+1))
	if err != nil || len(data) > maxSize || len(bytes.TrimSpace(data)) == 0 || !utf8.Valid(data) {
		return
	}
	if isSecret() {
		return
	}
	sum := sha1.Sum(data)
	id := hex.EncodeToString(sum[:8])
	for _, e := range load(false) { // same text copied again: move it to the top
		if strings.HasSuffix(e.path, "-"+id) {
			os.Remove(e.path)
		}
	}
	name := fmt.Sprintf("%d-%s", time.Now().UnixNano(), id)
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		return
	}
	all := load(false)
	for _, e := range all[min(len(all), maxEntries):] {
		os.Remove(e.path)
	}
}

func preview(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if utf8.RuneCountInString(s) > previewLen {
		r := []rune(s)
		s = string(r[:previewLen-3]) + "..."
	}
	return s
}

func pick() {
	es := load(true)
	if len(es) == 0 {
		return
	}
	lines := make([]string, len(es))
	for i, e := range es {
		lines[i] = fmt.Sprintf("%3d  %s", i+1, preview(e.data))
	}
	cmd := exec.Command("wofi", "--dmenu", "--prompt", "clip>", "--insensitive", "--width", "760", "--lines", "15")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	out, err := cmd.Output()
	if err != nil {
		return
	}
	n, err := strconv.Atoi(strings.Fields(string(out) + " x")[0])
	if err != nil || n < 1 || n > len(es) {
		return
	}
	cp := exec.Command("wl-copy")
	cp.Stdin = bytes.NewReader(es[n-1].data)
	cp.Run()
}

func main() {
	home, _ := os.UserHomeDir()
	dir = filepath.Join(home, ".cache", "clip")
	os.MkdirAll(dir, 0o700)
	os.Chmod(dir, 0o700)

	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	switch arg {
	case "store":
		store()
	case "pick":
		pick()
	case "list":
		for i, e := range load(true) {
			fmt.Printf("%3d  %s\n", i+1, preview(e.data))
		}
	case "clear":
		for _, e := range load(false) {
			os.Remove(e.path)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: clip store|pick|list|clear")
		os.Exit(2)
	}
}
