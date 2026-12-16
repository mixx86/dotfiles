// min -- minimize / restore windows in sway (it has no real minimize: they
// go to the scratchpad, like the drop-down terminal does).
//
//	min       minimize the focused window              (sway Mod+m)
//	min -r    restore one: wofi list if there are more  (sway Mod+Shift+m)
//
// A tiled window gets the mark "_min_tiled" before hiding so it comes back
// tiled in the current workspace; floating windows come back floating.
// The drop-down terminal (app_id dropterm) is never listed.
//
// Build: go build -o ~/.local/bin/min main.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const tiledMark = "_min_tiled"

type node struct {
	ID       int64    `json:"id"`
	Type     string   `json:"type"`
	Name     string   `json:"name"`
	AppID    *string  `json:"app_id"`
	Focused  bool     `json:"focused"`
	Marks    []string `json:"marks"`
	PID      int      `json:"pid"`
	Nodes    []*node  `json:"nodes"`
	Floating []*node  `json:"floating_nodes"`
	Props    *struct {
		Class string `json:"class"`
	} `json:"window_properties"`
}

func (n *node) isWindow() bool { return n.PID > 0 }

func (n *node) app() string {
	if n.AppID != nil && *n.AppID != "" {
		return *n.AppID
	}
	if n.Props != nil {
		return n.Props.Class
	}
	return "?"
}

func (n *node) has(mark string) bool {
	for _, m := range n.Marks {
		if m == mark {
			return true
		}
	}
	return false
}

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "min: "+f+"\n", a...)
	os.Exit(1)
}

func sway(cmd string) {
	if err := exec.Command("swaymsg", "-q", cmd).Run(); err != nil {
		die("swaymsg %q: %v", cmd, err)
	}
}

func tree() *node {
	raw, err := exec.Command("swaymsg", "-r", "-t", "get_tree").Output()
	if err != nil {
		die("swaymsg: %v", err)
	}
	var root node
	if err := json.Unmarshal(raw, &root); err != nil {
		die("%v", err)
	}
	return &root
}

// walk visits every node; floating reports whether it hangs from floating_nodes.
func walk(n *node, floating bool, f func(n *node, floating bool)) {
	f(n, floating)
	for _, c := range n.Nodes {
		walk(c, floating, f)
	}
	for _, c := range n.Floating {
		walk(c, true, f)
	}
}

func minimize() {
	var cur *node
	var fl bool
	walk(tree(), false, func(n *node, floating bool) {
		if n.Focused && n.isWindow() {
			cur, fl = n, floating
		}
	})
	if cur == nil {
		return // focus on an empty workspace
	}
	sel := fmt.Sprintf("[con_id=%d] ", cur.ID)
	if !fl {
		sway(sel + "mark --add " + tiledMark)
	}
	sway(sel + "move scratchpad")
}

func restore() {
	var hidden []*node
	walk(tree(), false, func(n *node, _ bool) {
		if n.Type == "workspace" && n.Name == "__i3_scratch" {
			walk(n, true, func(w *node, _ bool) {
				if w.isWindow() && w.app() != "dropterm" {
					hidden = append(hidden, w)
				}
			})
		}
	})
	if len(hidden) == 0 {
		return
	}
	pick := hidden[0]
	if len(hidden) > 1 {
		var lines []string
		for i, w := range hidden {
			lines = append(lines, fmt.Sprintf("%d  %-14s %s", i+1, w.app(), w.Name))
		}
		cmd := exec.Command("wofi", "--dmenu", "--prompt", "min>", "--insensitive")
		cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
		out, err := cmd.Output()
		if err != nil {
			return // closed with Esc
		}
		var i int
		if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &i); err != nil || i < 1 || i > len(hidden) {
			return
		}
		pick = hidden[i-1]
	}
	sel := fmt.Sprintf("[con_id=%d] ", pick.ID)
	sway(sel + "scratchpad show")
	if pick.has(tiledMark) {
		sway(sel + "floating disable, unmark " + tiledMark)
	}
	sway(sel + "focus")
}

func main() {
	switch {
	case len(os.Args) == 1:
		minimize()
	case len(os.Args) == 2 && os.Args[1] == "-r":
		restore()
	default:
		die("uso: min | min -r")
	}
}
