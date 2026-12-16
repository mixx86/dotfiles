// ws -- 10 workspaces per monitor (sway Mod+1..0, Mod+Shift+1..0).
//
//	ws N        go to workspace N (1..10) of the monitor that has the focus
//	ws -m N     move the focused window to workspace N of that monitor
//
// Monitors are numbered left to right; monitor k owns the workspaces named
// "k*10+N:N" (left: 1:1..10:10, right: 11:1..20:10). waybar shows only the
// part after the colon, so every monitor shows 1..10. The focus follows the
// mouse, so N is taken from the monitor under the pointer.
//
// Build: go build -o ~/.local/bin/ws main.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
)

type output struct {
	Name    string `json:"name"`
	Active  bool   `json:"active"`
	Focused bool   `json:"focused"`
	Rect    struct {
		X, Y int
	} `json:"rect"`
}

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "ws: "+f+"\n", a...)
	os.Exit(1)
}

func main() {
	args := os.Args[1:]
	move := len(args) > 0 && args[0] == "-m"
	if move {
		args = args[1:]
	}
	if len(args) != 1 {
		die("uso: ws [-m] N")
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 || n > 10 {
		die("N tiene que ser 1..10")
	}

	raw, err := exec.Command("swaymsg", "-r", "-t", "get_outputs").Output()
	if err != nil {
		die("swaymsg: %v", err)
	}
	var outs []output
	if err := json.Unmarshal(raw, &outs); err != nil {
		die("%v", err)
	}
	var act []output
	for _, o := range outs {
		if o.Active {
			act = append(act, o)
		}
	}
	sort.Slice(act, func(i, j int) bool {
		if act[i].Rect.X != act[j].Rect.X {
			return act[i].Rect.X < act[j].Rect.X
		}
		return act[i].Rect.Y < act[j].Rect.Y
	})
	idx := 0
	for i, o := range act {
		if o.Focused {
			idx = i
		}
	}

	name := fmt.Sprintf("%d:%d", idx*10+n, n)
	cmd := "workspace " + name
	if move {
		cmd = "move container to workspace " + name
	}
	// the new workspace is created on the focused output, which is the one we want
	if err := exec.Command("swaymsg", "-q", cmd).Run(); err != nil {
		die("swaymsg %s: %v", cmd, err)
	}
}
