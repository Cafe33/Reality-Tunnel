package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var demo bool
var tty = func() bool {
	fi, e := os.Stdout.Stat()
	return e == nil && fi.Mode()&os.ModeCharDevice != 0 && os.Getenv("TERM") != "dumb" && os.Getenv("RT_PLAIN") != "1"
}()

func color(code, s string) string {
	if !tty || os.Getenv("NO_COLOR") != "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
func aqua(s string) string  { return color("1;96", s) }
func muted(s string) string { return color("90", s) }
func lime(s string) string  { return color("1;92", s) }
func gold(s string) string  { return color("1;93", s) }
func line()                 { fmt.Println(muted("  " + strings.Repeat("─", 72))) }
func header(name string) {
	if tty {
		fmt.Print("\x1b[2J\x1b[H")
	}
	badge := aqua("  TUNNEL MANAGER")
	if demo {
		badge = gold("  PREVIEW")
	}
	fmt.Println("  " + color("1;30;106", " RT  ") + aqua("  REALITY TUNNEL ") + muted("1.0 /   ") + color("1;97", fmt.Sprintf("%-22s", name)) + badge)
	line()
}
func panel(t string)         { fmt.Println(); fmt.Println("  " + aqua(t)); line() }
func option(i int, v string) { fmt.Printf("\n  %s  %s\n", aqua(fmt.Sprintf("[%d]", i)), v) }
func drawHome(items []record, preview bool) {
	demo = preview
	header("Dashboard")
	active := 0
	for _, v := range items {
		if serviceStatus(v.Name+".service") == "active" {
			active++
		}
	}
	fmt.Printf("  %s    %s    %s\n", lime(fmt.Sprintf("%d running", active)), muted(fmt.Sprintf("%d configured", len(items))), muted("TCP / TLS 1.3    •    v2.5 core"))
	line()
	fmt.Println("  " + muted("MANAGE") + "                         " + muted("TOOLS"))
	labels := []string{"", "New tunnel", "Pairing information", "Tunnel status", "Speed test", "Remove tunnel", "Resource usage", "Exit", "Test results"}
	for _, p := range [][2]int{{1, 4}, {2, 8}, {3, 5}, {7, 6}} {
		fmt.Printf("\n  %s  %-23s   %s  %s\n", aqua(fmt.Sprintf("[%d]", p[0])), labels[p[0]], aqua(fmt.Sprintf("[%d]", p[1])), labels[p[1]])
	}
	fmt.Println()
	line()
}
func (m *menuReader) pairing() error {
	all, e := records()
	if e != nil {
		return e
	}
	var opts []string
	var sources []record
	for _, v := range all {
		if v.Role == "portal" {
			opts = append(opts, v.Kind+"  /  "+v.Endpoint+"  /  "+v.Ports)
			sources = append(sources, v)
		}
	}
	if len(opts) == 0 {
		return errors.New("open this on the server that generated the code")
	}
	i, e := m.choice("Reveal private code", append(opts, "Back")...)
	if e != nil || i > len(sources) {
		return e
	}
	v := sources[i-1]
	ip, port, e := net.SplitHostPort(v.Endpoint)
	if e != nil {
		return e
	}
	n, e := strconv.Atoi(port)
	if e != nil {
		return e
	}
	maps, e := parseMappings(v.Ports)
	if e != nil {
		return e
	}
	code := enrollment{IP: ip, LinkPort: n, SNI: v.SNI}
	if !v.Entry {
		code.Mode = "direct"
	}
	seen := map[int]bool{}
	for _, p := range maps {
		if !seen[p.target] {
			code.Ports = append(code.Ports, p.target)
			seen[p.target] = true
		}
	}
	for f, dst := range map[string]*string{"pin.txt": &code.Pin, "token": &code.Token} {
		b, e := os.ReadFile(filepath.Join(stateRoot, v.Name, "keys", f))
		if e != nil {
			return e
		}
		*dst = strings.TrimSpace(string(b))
	}
	b, e := json.Marshal(code)
	if e != nil {
		return e
	}
	fmt.Println(gold("  Private pairing code  /  share only with your peer"))
	fmt.Println("RT1." + base64.RawURLEncoding.EncodeToString(b))
	return nil
}
func report(resources bool) error {
	items, e := records()
	if e != nil {
		return e
	}
	shown := 0
	for i, v := range items {
		if resources {
			showItem(i, v)
			continue
		}
		if !v.Entry {
			continue
		}
		panel(v.Kind + "  /  " + v.Ports)
		shown++
		if !result(v) {
			fmt.Println("  Waiting for the first check")
		}
		var r reading
		if b, e := os.ReadFile(filepath.Join(stateRoot, v.Name, "latest.json")); e == nil && json.Unmarshal(b, &r) == nil {
			fmt.Println("  Manual test / " + r.At.Local().Format("2006-01-02 15:04"))
			drawRate(r.Sample)
		}
	}
	if len(items) == 0 || !resources && shown == 0 {
		fmt.Println("  No matching tunnels on this server. Speed results are on Iran.")
	}
	return nil
}
func (m *menuReader) privateCode() (string, error) {
	if os.Getenv("TERM") != "" {
		cmd := exec.Command("stty", "-echo")
		cmd.Stdin = os.Stdin
		if cmd.Run() == nil {
			defer func() { cmd := exec.Command("stty", "echo"); cmd.Stdin = os.Stdin; cmd.Run(); fmt.Println() }()
		}
	}
	return m.read("Private RT1 code: ")
}
func drawRate(s sample) {
	peak := max(1.0, s.Down, s.Up)
	fmt.Printf("  RTT  %.2f ms\n", s.RTT)
	for _, x := range []struct {
		label string
		v     float64
		c     string
	}{{"DOWN", s.Down, "96"}, {"UP  ", s.Up, "92"}} {
		n := int(24 * x.v / peak)
		fmt.Printf("  %s  %s%s  %8.1f Mbps\n", x.label, color(x.c, strings.Repeat("█", n)), color("90", strings.Repeat("░", 24-n)), x.v)
	}
}
func result(v record) bool {
	var r reading
	b, e := os.ReadFile(filepath.Join(stateRoot, v.Name, "first-run.json"))
	if e != nil || json.Unmarshal(b, &r) != nil {
		return false
	}
	fmt.Println("  First test  /  " + r.At.Local().Format("2006-01-02 15:04"))
	if r.Problem != "" {
		fmt.Println("  " + strconv.QuoteToASCII(r.Problem))
	} else {
		drawRate(r.Sample)
	}
	return true
}
func waitResult(v record) {
	fmt.Println("  First link check   /   up to 32 MiB")
	for i := 0; i < 32; i++ {
		if result(v) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	fmt.Println("  Pending. See Status for the result.")
}
func showItem(i int, v record) {
	status := serviceStatus(v.Name + ".service")
	badge := gold(status)
	if status == "active" {
		badge = lime("● running")
	}
	panel(fmt.Sprintf("%02d   %s   /   %s", i+1, v.Kind, badge))
	fmt.Printf("  %s\n  Link  %s   •   SNI  %s\n  Ports  %s\n", v.Name, v.Endpoint, v.SNI, v.Ports)
	b, e := exec.Command("systemctl", "show", v.Name+".service", "-p", "MainPID", "--value").Output()
	if e == nil {
		if pid, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil && pid > 0 {
			data, _ := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "pcpu=,rss=").Output()
			a := strings.Fields(string(data))
			if len(a) == 2 {
				kb, _ := strconv.Atoi(a[1])
				fmt.Printf("  CPU avg  %s%%   •   RSS  %.1f MiB\n", a[0], float64(kb)/1024)
			}
		}
	}
	if v.Entry && !result(v) {
		fmt.Println("  First test pending")
	}
}
func (m *menuReader) speedMenu() error {
	all, e := records()
	if e != nil {
		return e
	}
	var items []record
	var opts []string
	for _, v := range all {
		if v.Entry && serviceStatus(v.Name+".service") == "active" {
			items = append(items, v)
			opts = append(opts, v.Kind+"  /  "+v.Ports+"  /  "+v.Endpoint)
		}
	}
	if len(items) == 0 {
		return errors.New("run this test on Iran with an active entry")
	}
	n, e := m.choice("Active links", append(opts, "Back")...)
	if e != nil || n > len(items) {
		return e
	}
	i, e := m.choice("Shared bandwidth / max payload both ways", "Quick   32 MiB", "Normal  256 MiB", "Long    2 GiB", "Back")
	if e != nil || i == 4 {
		return e
	}
	return measureUnit(items[n-1].Name, []byte{10, 20, 60}[i-1])
}
