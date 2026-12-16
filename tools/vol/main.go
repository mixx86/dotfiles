// vol -- change the volume of the output that is actually playing, not
// always the default one (sway F9/F10 and the media keys).
//
//	vol up | down | mute
//
// Target: the only sink in RUNNING state; if none or several are running,
// the default sink. Steps of 5%, capped at 100%. The sink acted on becomes
// the default, so waybar shows its volume.
//
// Build: go build -o ~/.local/bin/vol main.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type sink struct {
	Name  string            `json:"name"`
	State string            `json:"state"`
	Props map[string]string `json:"properties"`
}

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "vol: "+f+"\n", a...)
	os.Exit(1)
}

// target returns the PipeWire object id of the sink to act on.
func target() string {
	raw, err := exec.Command("pactl", "-f", "json", "list", "sinks").Output()
	if err != nil {
		return "@DEFAULT_AUDIO_SINK@"
	}
	var sinks []sink
	if json.Unmarshal(raw, &sinks) != nil {
		return "@DEFAULT_AUDIO_SINK@"
	}
	var running []sink
	for _, s := range sinks {
		if strings.EqualFold(s.State, "RUNNING") {
			running = append(running, s)
		}
	}
	if len(running) == 1 {
		if id := running[0].Props["object.id"]; id != "" {
			// make it the default too, so waybar (which shows the default
			// sink) follows the output that is really in use
			def, _ := exec.Command("pactl", "get-default-sink").Output()
			if strings.TrimSpace(string(def)) != running[0].Name {
				exec.Command("wpctl", "set-default", id).Run()
			}
			return id
		}
	}
	return "@DEFAULT_AUDIO_SINK@"
}

func main() {
	if len(os.Args) != 2 {
		die("uso: vol up|down|mute")
	}
	t := target()
	var args []string
	switch os.Args[1] {
	case "up":
		args = []string{"set-volume", t, "5%+", "-l", "1.0"}
	case "down":
		args = []string{"set-volume", t, "5%-"}
	case "mute":
		args = []string{"set-mute", t, "toggle"}
	default:
		die("uso: vol up|down|mute")
	}
	if out, err := exec.Command("wpctl", args...).CombinedOutput(); err != nil {
		die("wpctl %s: %v %s", strings.Join(args, " "), err, out)
	}
}
