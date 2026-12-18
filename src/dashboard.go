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

func paint(code, s string) string {
	if !tty || os.Getenv("NO_COLOR") != "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
func aqua(s string) string  { return paint("1;96", s) }
func muted(s string) string { return paint("90", s) }
func lime(s string) string  { return paint("1;92", s) }
func gold(s string) string  { return paint("1;93", s) }
func line()                 { fmt.Println(muted("  " + strings.Repeat("─", 72))) }
func header(name string) {
	if tty {
		fmt.Print("\x1b[2J\x1b[H")
	}
	badge := aqua("  TUNNEL MANAGER")
	if sandboxDemo {
		badge = gold("  LOCAL")
	} else if demo {
		badge = gold("  PREVIEW")
	}
	fmt.Println("  " + paint("1;30;106", "  R  ") + aqua("  REALITY TUNNEL ") + muted("1.1.2 /   ") + paint("1;97", fmt.Sprintf("%-22s", name)) + badge)
	line()
}

func panel(t string)         { fmt.Println("\n  " + aqua(t)) }
func option(i int, v string) { fmt.Printf("\n  %s  %s\n", aqua(fmt.Sprintf("[%d]", i)), v) }
func actions() {
	fmt.Println("  " + muted("MANAGE") + "                         " + muted("TOOLS"))
	labels := []string{"", "New tunnel", "Edit tunnel", "Tunnel status", "Remove tunnel", "Full uninstall", "Exit"}
	for _, p := range [][2]int{{1, 4}, {2, 5}, {3, 6}} {
		fmt.Printf("\n  %s  %-23s   %s  %s\n", aqua(fmt.Sprintf("[%d]", p[0])), labels[p[0]], aqua(fmt.Sprintf("[%d]", p[1])), labels[p[1]])
	}
	fmt.Println()
	line()
}
func drawHome(_ []record, preview bool) { demo = preview; header("Dashboard"); actions() }

var routes = [2]string{"Direct", "Reverse"}

func drawBench(p pair, name string, n int, rr [2]sample, fail [2]string, best int) {
	title := "Link benchmark"
	if n == 2 {
		title = "Choose a route"
	}
	header(title)
	fmt.Printf("  %s   %s\n", aqua("Direct + Reverse"), muted(p.IP))
	if name == "" {
		name = "off"
	}
	fmt.Printf("  %s  %s    %s %d\n", muted("SNI"), name, muted("TCP"), p.Base+1)
	current := "Finished"
	if n < 2 {
		current = routes[n] + " / TCP/TLS"
	}
	fmt.Printf("  %s%s  %2d/2   %s\n", aqua(strings.Repeat("━", 14*n)), muted(strings.Repeat("─", 28-n*14)), n, current)
	line()
	fmt.Println("  " + muted("PROTOCOL") + "       " + aqua("DIRECT") + "                       " + paint("1;95", "REVERSE"))
	fmt.Println(muted("                 ID   RTT    DOWN      UP     ID   RTT    DOWN      UP"))
	passed := 0
	cell := func(i int) string {
		if fail[i] != "" {
			return gold(fmt.Sprintf("%-29s", "   unavailable"))
		}
		if n == i {
			return aqua(fmt.Sprintf("%-29s", "   testing ..."))
		}
		if n < i {
			return muted(fmt.Sprintf("%-29s", "   -"))
		}
		passed++
		r := rr[i]
		v := fmt.Sprintf("%02d %5.1f %7.1f %7.1f    ", i+1, r.RTT, r.Down, r.Up)
		if n == 2 && i == best {
			return lime(v)
		}
		return v
	}
	fmt.Printf("  %-15s%s%s\n", "TCP/TLS", cell(0), cell(1))
	line()
	fmt.Printf("  %s    %s    %s\n", muted("RTT ms  /  Mbps"), lime(fmt.Sprintf("%d passed", passed)), gold(fmt.Sprintf("%d failed", n-passed)))
	if n == 2 && best >= 0 {
		fmt.Printf("  %s  %s / TCP/TLS   %s\n", lime(fmt.Sprintf("BEST  %02d", best+1)), routes[best], muted(fmt.Sprintf("score %.1f", score(rr[best]))))
	}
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
	fmt.Printf("  %s %.2f ms     %s %.1f Mbps     %s %.1f Mbps\n", muted("RTT"), s.RTT, aqua("DOWN"), s.Down, lime("UP"), s.Up)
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
