// sys -- minimal fetch: text and the palette, no logos.
// Build: go build -o ~/.local/bin/sys main.go
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

const (
	dim   = "\033[38;2;80;80;80m"
	light = "\033[38;2;208;208;208m"
	reset = "\033[0m"
)

func readKV(path, sep string) map[string]string {
	m := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), sep)
		if ok {
			k = strings.TrimSpace(k)
			if _, seen := m[k]; !seen {
				m[k] = strings.Trim(strings.TrimSpace(v), `"`)
			}
		}
	}
	return m
}

func first(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

func uptime() string {
	f := strings.Fields(first("/proc/uptime"))
	if len(f) == 0 {
		return "?"
	}
	s, _ := strconv.ParseFloat(f[0], 64)
	d, h, m := int(s)/86400, int(s)%86400/3600, int(s)%3600/60
	if d > 0 {
		return fmt.Sprintf("%dd %dh %dm", d, h, m)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}

func cpuName() string {
	n := readKV("/proc/cpuinfo", ":")["model name"]
	for _, junk := range []string{"(R)", "(TM)", "(tm)", " CPU", "12th Gen ", "13th Gen ", "14th Gen "} {
		n = strings.ReplaceAll(n, junk, "")
	}
	return strings.Join(strings.Fields(n), " ")
}

func mem() string {
	m := readKV("/proc/meminfo", ":")
	kb := func(k string) float64 { v, _ := strconv.ParseFloat(strings.Fields(m[k] + " 0")[0], 64); return v }
	t, a := kb("MemTotal"), kb("MemAvailable")
	return fmt.Sprintf("%.1fG / %.1fG", (t-a)/1048576, t/1048576)
}

func disk() string {
	var s syscall.Statfs_t
	if syscall.Statfs("/", &s) != nil {
		return "?"
	}
	bs := uint64(s.Bsize)
	total, free := s.Blocks*bs, s.Bfree*bs
	g := func(b uint64) string { return fmt.Sprintf("%.0fG", float64(b)/(1<<30)) }
	return g(total-free) + " / " + g(total)
}

func vms() int {
	ents, _ := os.ReadDir("/proc")
	n := 0
	for _, e := range ents {
		if b, err := os.ReadFile("/proc/" + e.Name() + "/comm"); err == nil && strings.HasPrefix(string(b), "qemu") {
			n++
		}
	}
	return n
}

func wm() string {
	out, err := exec.Command("swaymsg", "-t", "get_version", "-r").Output()
	if err != nil {
		return "?"
	}
	var v struct {
		HumanReadable string `json:"human_readable"`
	}
	json.Unmarshal(out, &v)
	return "swayfx " + strings.Fields(v.HumanReadable + " ?")[0]
}

func main() {
	osr := readKV("/etc/os-release", "=")
	host, _ := os.Hostname()
	name := os.Getenv("USER")
	if u, err := user.Current(); err == nil && name == "" {
		name = u.Username
	}
	rows := [][2]string{
		{"os", osr["NAME"] + " " + osr["VERSION_ID"]},
		{"kernel", first("/proc/sys/kernel/osrelease")},
		{"wm", wm()},
		{"uptime", uptime()},
		{"cpu", fmt.Sprintf("%s (%d)", cpuName(), runtime.NumCPU())},
		{"load", strings.Join(strings.Fields(first("/proc/loadavg"))[:3], " ")},
		{"mem", mem()},
		{"disk", disk()},
		{"vms", fmt.Sprintf("%d qemu", vms())},
	}
	fmt.Printf("\n  %s%s%s@%s%s%s\n", light, name, dim, light, host, reset)
	for _, r := range rows {
		fmt.Printf("  %s%-7s%s %s%s\n", dim, r[0], light, r[1], reset)
	}
	fmt.Print("\n  ")
	for c := 0; c < 8; c++ {
		fmt.Printf("\033[4%dm   ", c)
	}
	fmt.Print(reset + "\n  ")
	for c := 0; c < 8; c++ {
		fmt.Printf("\033[10%dm   ", c)
	}
	fmt.Print(reset + "\n\n")
}
