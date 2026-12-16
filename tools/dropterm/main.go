// dropterm -- quake-style kitty (sway Mod+º). Lives in the sway scratchpad;
// sway's for_window rule moves it there on creation, this toggles it.
// Build: go build -o ~/.local/bin/dropterm main.go
package main

import (
	"bytes"
	"os"
	"os/exec"
	"time"
)

const show = `[app_id="dropterm"] scratchpad show, resize set width 100ppt height 45ppt, move position 0 0`

func exists() bool {
	out, err := exec.Command("swaymsg", "-t", "get_tree").Output()
	return err == nil && bytes.Contains(out, []byte(`"app_id": "dropterm"`))
}

func main() {
	if !exists() {
		home, _ := os.UserHomeDir()
		k := exec.Command("kitty", "-1", "--class", "dropterm", "--directory", home)
		if err := k.Start(); err != nil {
			os.Exit(1)
		}
		k.Process.Release()
		for i := 0; i < 30 && !exists(); i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	exec.Command("swaymsg", "-q", show).Run()
}
