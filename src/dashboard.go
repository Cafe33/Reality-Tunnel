package main

import (
	"encoding/json"

	"fmt"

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

const cyan = "83;225;243"
const violet = "184;151;255"
const mint = "89;232;170"
const amber = "255;199;103"
const rose = "255;113;139"
const pale = "220;231;248"

func ink(rgb, s string) string  { return color("38;2;"+rgb, s) }
func chip(rgb, s string) string { return color("1;38;2;14;19;36;48;2;"+rgb, " "+s+" ") }
func aqua(s string) string      { return ink(cyan, s) }
func lime(s string) string      { return ink(mint, s) }
func muted(s string) string     { return ink("141;158;187", s) }
func gold(s string) string      { return ink(amber, s) }
func line()                     { fmt.Println("  " + ink("58;80;117", strings.Repeat("─", 44))) }
func header(name string) {
	if tty && !sandboxDemo {
		fmt.Print("\x1b[2J\x1b[H")
	}
	fmt.Println("\n  " + chip(cyan, "RT") + color("1;97", "  REALITY ") + ink(violet, "TUNNEL") + muted("   v1.1.0"))
	tag := chip(mint, "TLS 1.3")
	if sandboxDemo {
		tag = chip(amber, "LOCAL")
	} else if demo {
		tag = chip(amber, "PREVIEW")
	}
	fmt.Println("  " + tag + "  " + ink(pale, name))
	line()
}
func panel(t string) { fmt.Println("\n  " + ink(violet, "┃ ") + ink(pale, t)) }
func option(i int, v string) {
	c := cyan
	if v == "Reverse" || strings.HasPrefix(v, "Kharej") {
		c = violet
	}
	if strings.HasPrefix(v, "Remove") {
		c = rose
	}
	if v == "Cancel" {
		c = "146;161;183"
	}
	fmt.Printf("  %s  %s\n", chip(c, strconv.Itoa(i)), ink(c, v))
}
func actions() {
	fmt.Println("\n  " + muted("MANAGE                SYSTEM"))
	labels := []string{"", "New tunnel", "Edit tunnel", "Tunnel status", "Remove tunnel", "Full uninstall", "Exit"}
	colors := []string{"", cyan, violet, mint, amber, rose, pale}
	for i := 1; i <= 3; i++ {
		fmt.Printf("\n  %s  %s   %s  %s\n", chip(colors[i], strconv.Itoa(i)), ink(colors[i], fmt.Sprintf("%-14s", labels[i])), chip(colors[i+3], strconv.Itoa(i+3)), ink(colors[i+3], labels[i+3]))
	}
	fmt.Println()
	line()
}
func drawHome(items []record, preview bool) {
	demo = preview
	header("Dashboard")
	active := 0
	for _, v := range items {
		if serviceStatus(v.Name+".service") == "active" {
			active++
		}
	}
	fmt.Printf("  %s    %s    %s\n", lime(fmt.Sprintf("● %d live", active)), muted(fmt.Sprintf("%d saved", len(items))), aqua("TCP / TLS 1.3"))
	actions()
}
func routeHeading(i int, label string) {
	c := []string{cyan, violet}[i]
	fmt.Printf("\n  %s  %s   %s\n", chip(c, fmt.Sprintf("0%d", i+1)), ink(c, strings.ToUpper(label)), muted("measuring ..."))
}
func (m *menuReader) privateCode() (string, error) {
	if os.Getenv("TERM") != "" {
		cmd := exec.Command("stty", "-echo")
		cmd.Stdin = os.Stdin
		if cmd.Run() == nil {
			defer func() { cmd := exec.Command("stty", "echo"); cmd.Stdin = os.Stdin; cmd.Run(); fmt.Println() }()
		}
	}
	return m.read("Private RT11 code: ")
}
func drawRate(s sample) {
	c := cyan
	if s.Reverse {
		c = violet
	}
	fmt.Printf("  %s   %s\n", muted("RTT "), gold(fmt.Sprintf("%.2f ms", s.RTT)))
	peak := max(1.0, s.Down, s.Up)
	for _, x := range []struct {
		label, rgb string
		v          float64
	}{{"↓ DL", c, s.Down}, {"↑ UL", mint, s.Up}} {
		n := int(16*x.v/peak + 0.5)
		fmt.Println("  " + ink(x.rgb, x.label) + "  " + ink(x.rgb, strings.Repeat("━", n)) + ink("63;74;99", strings.Repeat("─", 16-n)) + " " + ink(pale, fmt.Sprintf("%8.1f", x.v)) + muted(" Mbps"))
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
