// proj -- projects in ~/Docs/dev (and inside group dirs marked with .proj-group), most recently modified first.
//
//	proj          print the list (used by the zsh Ctrl+F widget)
//	proj --open   pick one with wofi and open kitty there (sway Mod+p)
//
// Build: go build -o ~/.local/bin/proj main.go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

func list(dev string) []string {
	ents, err := os.ReadDir(dev)
	if err != nil {
		fmt.Fprintln(os.Stderr, "proj:", err)
		os.Exit(1)
	}
	type p struct {
		name string
		mt   int64
	}
	var ps []p
	add := func(name string, e os.DirEntry) {
		if info, err := e.Info(); err == nil {
			ps = append(ps, p{name, info.ModTime().UnixNano()})
		}
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		// a dir holding a .proj-group marker is a category (xen/, lnn/...):
		// list its subdirs as "group/project" instead of the group itself.
		group := filepath.Join(dev, e.Name())
		if _, err := os.Stat(filepath.Join(group, ".proj-group")); err == nil {
			subs, _ := os.ReadDir(group)
			for _, s := range subs {
				if s.IsDir() {
					add(e.Name()+"/"+s.Name(), s)
				}
			}
			continue
		}
		add(e.Name(), e)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].mt > ps[j].mt })
	out := make([]string, len(ps))
	for i, x := range ps {
		out[i] = x.name
	}
	return out
}

func main() {
	home, _ := os.UserHomeDir()
	dev := filepath.Join(home, "Docs", "dev")
	names := list(dev)

	if len(os.Args) < 2 || os.Args[1] != "--open" {
		fmt.Println(strings.Join(names, "\n"))
		return
	}

	cmd := exec.Command("wofi", "--dmenu", "--prompt", "proj>", "--insensitive")
	cmd.Stdin = strings.NewReader(strings.Join(names, "\n"))
	out, err := cmd.Output()
	pick := strings.TrimSpace(string(out))
	if err != nil || pick == "" {
		return
	}
	dir := filepath.Join(dev, pick)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return
	}
	kitty, err := exec.LookPath("kitty")
	if err != nil {
		fmt.Fprintln(os.Stderr, "proj: kitty not found")
		os.Exit(1)
	}
	syscall.Exec(kitty, []string{"kitty", "-1", "--directory", dir}, os.Environ())
}
