// wall -- switch the wallpaper on both monitors.
//
//	wall            list available wallpapers and the current one
//	wall <name>     apply (grid scan prompt hexdump mono topo dither asm regs zorin)
//
// Points ~/.local/share/backgrounds/phosphor/current-<WxH> at the chosen image
// (sway's config reads those symlinks at startup) and tells sway right away.
// Build: go build -o ~/.local/bin/wall main.go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var outputs = []struct{ name, res string }{
	{"HDMI-A-2", "1920x1080"},
	{"DP-1", "1440x900"},
}

const zorin = "2026-04-28-20-14-34-170353-zorin_os-sistema_operativo-linux-tablet-montana-3840x2160.jpg"

func main() {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".local/share/backgrounds/phosphor")

	if len(os.Args) < 2 {
		ents, _ := os.ReadDir(dir)
		var names []string
		for _, e := range ents {
			if n, ok := strings.CutSuffix(e.Name(), "-1920x1080.png"); ok {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		fmt.Println(strings.Join(append(names, "zorin"), "\n"))
		cur, _ := os.Readlink(filepath.Join(dir, "current-1920x1080"))
		fmt.Println("actual:", filepath.Base(cur))
		return
	}

	name := os.Args[1]
	for _, o := range outputs {
		src := filepath.Join(dir, name+"-"+o.res+".png")
		if name == "zorin" {
			src = filepath.Join(home, ".local/share/backgrounds", zorin)
		}
		if _, err := os.Stat(src); err != nil {
			fmt.Fprintln(os.Stderr, "wall: no existe:", name)
			os.Exit(1)
		}
		link := filepath.Join(dir, "current-"+o.res)
		tmp := link + ".tmp"
		os.Remove(tmp)
		if err := os.Symlink(src, tmp); err != nil {
			fmt.Fprintln(os.Stderr, "wall:", err)
			os.Exit(1)
		}
		os.Rename(tmp, link) // atomic replace
	}
	for _, o := range outputs {
		link := filepath.Join(dir, "current-"+o.res)
		exec.Command("swaymsg", "-q", fmt.Sprintf("output %s bg %s fill", o.name, link)).Run()
	}
}
