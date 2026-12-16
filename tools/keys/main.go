// keys -- sway keybinding cheat sheet (Mod+F1).
//
//	keys          wofi with every binding in ~/.config/sway/config; picking one runs it
//	keys -p       just print the table
//
// Reads the live config file, so it is always up to date. Expands `set $var`,
// follows `mode "name" { ... }` blocks and skips comments.
// Build: go build -o ~/.local/bin/keys main.go
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type binding struct {
	mode, keys, cmd string
}

var (
	reSet  = regexp.MustCompile(`^set\s+(\$\w+)\s+(.+)$`)
	reBind = regexp.MustCompile(`^bindsym\s+((?:--\S+\s+)*)(\S+)\s+(.+)$`)
	reMode = regexp.MustCompile(`^mode\s+"([^"]+)"\s*\{$`)
)

// pretty key names for the Spanish layout and common keysyms
var keyNames = map[string]string{
	"Mod4": "Super", "Mod1": "Alt", "masculine": "º", "minus": "-", "Return": "Enter",
	"space": "Space", "Escape": "Esc", "Print": "PrtSc", "XF86AudioMute": "Mute",
	"XF86AudioLowerVolume": "Vol-", "XF86AudioRaiseVolume": "Vol+", "XF86AudioMicMute": "MicMute",
	"XF86MonBrightnessDown": "Bright-", "XF86MonBrightnessUp": "Bright+",
}

func expand(s string, vars map[string]string) string {
	// longest names first so $mod does not eat $mode
	names := make([]string, 0, len(vars))
	for k := range vars {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, k := range names {
		s = strings.ReplaceAll(s, k, vars[k])
	}
	return s
}

func prettyKeys(k string) string {
	parts := strings.Split(k, "+")
	for i, p := range parts {
		if n, ok := keyNames[p]; ok {
			parts[i] = n
		} else if len(p) == 1 {
			parts[i] = strings.ToUpper(p)
		}
	}
	return strings.Join(parts, "+")
}

func prettyCmd(c, home string) string {
	c = strings.ReplaceAll(c, home, "~")
	c = strings.TrimPrefix(c, "exec ")
	if len(c) > 70 {
		c = c[:67] + "..."
	}
	return c
}

func parse(path string) ([]binding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	vars := map[string]string{}
	var out []binding
	mode := ""
	sc := bufio.NewScanner(f)
	var cont string
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasSuffix(line, "\\") { // line continuation
			cont += strings.TrimSuffix(line, "\\") + " "
			continue
		}
		line, cont = cont+line, ""
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if m := reSet.FindStringSubmatch(line); m != nil {
			vars[m[1]] = expand(strings.TrimSpace(m[2]), vars)
			continue
		}
		if m := reMode.FindStringSubmatch(line); m != nil {
			mode = m[1]
			continue
		}
		if line == "}" {
			mode = ""
			continue
		}
		if m := reBind.FindStringSubmatch(line); m != nil {
			out = append(out, binding{mode, expand(m[2], vars), expand(m[3], vars)})
		}
	}
	return out, sc.Err()
}

func main() {
	home, _ := os.UserHomeDir()
	bs, err := parse(filepath.Join(home, ".config/sway/config"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "keys:", err)
		os.Exit(1)
	}

	w := 0
	for _, b := range bs {
		k := prettyKeys(b.keys)
		if b.mode != "" {
			k = "[" + b.mode + "] " + k
		}
		if len(k) > w {
			w = len(k)
		}
	}
	lines := make([]string, len(bs))
	for i, b := range bs {
		k := prettyKeys(b.keys)
		if b.mode != "" {
			k = "[" + b.mode + "] " + k
		}
		lines[i] = fmt.Sprintf("%-*s  %s", w, k, prettyCmd(b.cmd, home))
	}

	if len(os.Args) > 1 && os.Args[1] == "-p" {
		fmt.Println(strings.Join(lines, "\n"))
		return
	}

	cmd := exec.Command("wofi", "--dmenu", "--prompt", "keys>", "--insensitive", "--width", "760", "--lines", "20")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	out, err := cmd.Output()
	pick := strings.TrimRight(string(out), "\n")
	if err != nil || pick == "" {
		return
	}
	for i, l := range lines {
		if l == pick && bs[i].mode == "" {
			exec.Command("swaymsg", bs[i].cmd).Run()
			return
		}
	}
}
