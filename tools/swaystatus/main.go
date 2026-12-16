// swaystatus -- status line for swaybar (i3bar protocol), text only, phosphor.
//
//	cpu 3%  mem 4.1G  vm 2  net 10.0.0.2  vol 40%  vie 13 nov  18:42
//
// Labels in gray, values in light gray, red when something is wrong.
// Build: go build -o ~/.local/bin/swaystatus main.go
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	dim  = "#505050"
	fg   = "#d0d0d0"
	red  = "#d07070"
	tick = 2 * time.Second
)

type block struct {
	FullText  string `json:"full_text"`
	Color     string `json:"color"`
	Separator bool   `json:"separator"`
	SepWidth  int    `json:"separator_block_width"`
	Name      string `json:"name,omitempty"`
}

var days = [...]string{"dom", "lun", "mar", "mié", "jue", "vie", "sáb"}
var months = [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}

// --- cpu ---

var prevTotal, prevIdle uint64

func cpu() int {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan()
	fields := strings.Fields(sc.Text())[1:]
	var total, idle uint64
	for i, s := range fields {
		if i >= 8 { // guest/guest_nice are already in user/nice
			break
		}
		v, _ := strconv.ParseUint(s, 10, 64)
		total += v
		if i == 3 || i == 4 {
			idle += v
		}
	}
	dt, di := total-prevTotal, idle-prevIdle
	prevTotal, prevIdle = total, idle
	if dt == 0 {
		return 0
	}
	return int(100 * (dt - di) / dt)
}

// --- mem ---

func mem() string {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return "?"
	}
	defer f.Close()
	var total, avail float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), ":")
		n, _ := strconv.ParseFloat(strings.Fields(v)[0], 64)
		switch k {
		case "MemTotal":
			total = n
		case "MemAvailable":
			avail = n
		}
	}
	return fmt.Sprintf("%.1fG", (total-avail)/1048576)
}

// --- vms: processes whose name starts with qemu ---

func vms() int {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if e.Name()[0] < '0' || e.Name()[0] > '9' {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/comm")
		if err == nil && strings.HasPrefix(string(b), "qemu") {
			n++
		}
	}
	return n
}

// --- net: source address of the default route (UDP "connect" sends nothing) ---

func ip() string {
	c, err := net.Dial("udp4", "1.1.1.1:53")
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

// --- volume via wpctl ---

func vol() string {
	out, err := exec.Command("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@").Output()
	if err != nil {
		return "-"
	}
	f := strings.Fields(string(out)) // Volume: 0.46 [MUTED]
	if len(f) >= 3 && f[2] == "[MUTED]" {
		return "mute"
	}
	if len(f) < 2 {
		return "-"
	}
	v, _ := strconv.ParseFloat(f[1], 64)
	return fmt.Sprintf("%d%%", int(v*100+0.5))
}

func pair(bs []block, label, value, color string) []block {
	return append(bs,
		block{FullText: label, Color: dim, SepWidth: 7},
		block{FullText: value, Color: color, SepWidth: 22})
}

func main() {
	w := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(w)
	fmt.Fprint(w, "{\"version\":1}\n[\n[]\n")
	w.Flush()
	for {
		var bs []block
		c := cpu()
		col := fg
		if c >= 90 {
			col = red
		}
		bs = pair(bs, "cpu", fmt.Sprintf("%d%%", c), col)
		bs = pair(bs, "mem", mem(), fg)
		if n := vms(); n > 0 {
			bs = pair(bs, "vm", strconv.Itoa(n), fg)
		}
		if a := ip(); a != "" {
			bs = pair(bs, "net", a, fg)
		} else {
			bs = pair(bs, "net", "down", red)
		}
		bs = pair(bs, "vol", vol(), fg)
		t := time.Now()
		bs = append(bs, block{FullText: fmt.Sprintf("%s %02d %s  %02d:%02d",
			days[t.Weekday()], t.Day(), months[t.Month()-1], t.Hour(), t.Minute()), Color: fg})
		fmt.Fprint(w, ",")
		enc.Encode(bs) // Encode adds the newline
		w.Flush()
		time.Sleep(tick)
	}
}
