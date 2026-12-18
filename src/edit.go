package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

var sandboxDemo bool

func wild() string {
	if sandboxDemo {
		return "127.0.0.1"
	}
	return "0.0.0.0"
}

type plan struct {
	Pair  pair
	Route selection
}

func loadPlan(root string) (plan, error) {
	var v plan
	b, e := os.ReadFile(filepath.Join(root, "client.json"))
	if e == nil {
		e = json.Unmarshal(b, &v)
	}
	return v, e
}
func client(ctx context.Context, root string) error {
	v, e := loadPlan(root)
	if e != nil {
		return e
	}
	a := v.Pair.arguments(v.Route, root)[1:]
	if v.Route.Reverse {
		return portal(ctx, a)
	}
	return dialDirect(ctx, a)
}
func (m *menuReader) edit() error {
	items, e := records()
	if e != nil {
		return e
	}
	var opts []string
	var rr []record
	for _, r := range items {
		if _, e := loadPlan(filepath.Join(stateRoot, r.Name)); e == nil {
			opts = append(opts, r.Kind+" / "+r.Endpoint+" / "+r.Ports+" / "+r.SNI)
			rr = append(rr, r)
		}
	}
	if len(rr) == 0 {
		return errors.New("edit on Iran / requires a tunnel created with RT11")
	}
	id, e := m.choice("Edit on Iran", append(opts, "Cancel")...)
	if e != nil || id > len(rr) {
		return e
	}
	r := rr[id-1]
	root := filepath.Join(stateRoot, r.Name)
	v, e := loadPlan(root)
	if e != nil {
		return e
	}
	old := v
	name, e := m.read("  SNI / Enter keep / - off / + compare   > ")
	if e != nil {
		return e
	}
	if name == "+" {
		name = autoName()
		if name == "" {
			return errors.New("no verified site")
		}
	}
	if name != "" {
		if name == "-" {
			name = ""
		}
		v.Route.SNI, e = normalizeSNI(name)
		if e != nil {
			return e
		}
	}
	raw, e := m.read("  Replace public ports / Enter keep   > ")
	if e != nil {
		return e
	}
	if raw != "" {
		ports, e := parsePorts(raw)
		if e != nil {
			return e
		}
		prev, _ := portList(old.Route.Ports)
		for _, x := range ports {
			if x == v.Pair.Base || x == v.Pair.Base+1 {
				return errors.New("reserved port")
			}
			if !prev[uint16(x)] {
				l, e := net.Listen("tcp4", ":"+strconv.Itoa(x))
				if e != nil {
					return e
				}
				l.Close()
			}
		}
		v.Route.Ports = ports
	}
	if old.Route.SNI == v.Route.SNI && formatPorts(old.Route.Ports) == formatPorts(v.Route.Ports) {
		return nil
	}
	fmt.Printf("  New SNI %q / ports %v\n", v.Route.SNI, v.Route.Ports)
	id, e = m.choice("Reconnect this tunnel / active sessions will disconnect", "Cancel", "Apply")
	if e != nil || id != 2 {
		return e
	}
	d := clientTLS(v.Pair.Pin, "")
	ctrl, err := d.Dial("tcp4", v.Pair.addr("control"))
	if err != nil {
		return fmt.Errorf("edit requires reachable Kharej Pair TCP / no changes made: %w", err)
	}
	ctrl.Close()
	apply := func(x plan) error {
		if e := persist(filepath.Join(root, "client.json"), x); e != nil {
			return e
		}
		if e := system("restart", r.Name+".service"); e != nil {
			return e
		}
		time.Sleep(650 * time.Millisecond)
		if serviceStatus(r.Name+".service") != "active" {
			return errors.New("Iran listener failed")
		}
		return x.Pair.call(x.Route)
	}
	if e = apply(v); e != nil {
		return errors.Join(e, apply(old))
	}
	fmt.Println(lime("  Updated on both servers"))
	return nil
}
func (m *menuReader) uninstall() error {
	items, e := showRecords()
	if e != nil {
		return e
	}
	const bin = "/opt/reality-tunnel/reality-tunnel"
	fmt.Println("  THIS SERVER ONLY   /   remove all listed units, their keys and settings")
	fmt.Println("  " + bin + "   " + stateRoot + "/<listed units>")
	id, e := m.choice("Permanent removal", "Cancel", "Remove all Reality Tunnel services and binary")
	if e != nil || id != 2 {
		return errors.New("cancelled")
	}
	for _, r := range items {
		if e = removeUnit(r.Name); e != nil {
			return e
		}
	}
	if e = os.Remove(bin); e != nil && !os.IsNotExist(e) {
		return e
	}
	for _, d := range []string{stateRoot, filepath.Dir(bin)} {
		if e = os.Remove(d); e != nil && !os.IsNotExist(e) {
			fmt.Println("  Preserved", d, e)
		}
	}
	fmt.Println("  Uninstalled")
	return nil
}
func localDemo(ctx context.Context) error {
	sandboxDemo = true
	if len(os.Args) != 4 {
		return errors.New("local role + temporary directory required")
	}
	base := os.Args[3]
	code := filepath.Join(base, "invite")
	m := menuReader{input: bufio.NewScanner(os.Stdin)}
	if os.Args[2] == "kharej" {
		header("LOCAL   /   Kharej")
		p, e := createPair(base, "127.0.0.1")
		if e != nil {
			return e
		}
		if e = os.WriteFile(code, []byte(p.encode()), 0600); e != nil {
			return e
		}
		fmt.Println("  " + lime("● Local pairing") + muted("   /   127.0.0.1"))
		fmt.Printf("  %s  %s     %s  %s\n", muted("Pair"), aqua(strconv.Itoa(p.Base)), muted("Link"), paint("1;95", strconv.Itoa(p.Base+1)))
		fmt.Println("  " + lime("✓ Private code shared locally"))
		line()
		fmt.Println("  " + gold("PREVIEW") + "  " + aqua("Dashboard"))
		actions()
		fmt.Println("  " + gold("Choose a route in the Iran pane."))
		fmt.Println("  " + muted("Ctrl+C to stop this local server"))
		log.SetOutput(io.Discard)
		return runAgent(ctx, p, base, "127.0.0.1")
	}
	header("LOCAL   /   Iran")
	for i := 0; i < 100 && readText(code) == ""; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	p, e := decodePair(readText(code))
	if e != nil {
		return e
	}
	fmt.Println("  " + lime("✓ Local pairing") + "  " + muted("Loopback only"))
	return m.compare(p, "test.example.org")
}

func demoCommit(p pair, rev bool, name string, ports []int) error {
	root, e := os.MkdirTemp("", "rt-local-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(root)
	a, e := prepare(p, root, name, rev)
	if e != nil {
		return e
	}
	a.Ports = ports
	if e = persist(filepath.Join(root, "client.json"), plan{p, a}); e != nil {
		return e
	}
	if e = persist(filepath.Join(root, "first-run.json"), reading{}); e != nil {
		return e
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ch := make(chan error, 1)
	go func() { ch <- client(ctx, root) }()
	select {
	case e := <-ch:
		return e
	case <-time.After(300 * time.Millisecond):
	}
	if e = p.call(a); e != nil {
		return e
	}
	fmt.Println("  Local demo / benchmark only / no customer forwarding")
	s, e := socketMeasure(filepath.Join(root, "speed.sock"), "TLS", 20)
	if e != nil {
		return e
	}
	drawRate(s)
	fmt.Println("  " + lime("✓ Test complete") + "  " + muted("Enter to close"))
	bufio.NewReader(os.Stdin).ReadString(10)
	return nil
}
