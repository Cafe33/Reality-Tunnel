package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

func (a selection) label() string {
	if a.Reverse {
		return "Reverse"
	}
	return "Direct"
}
func (p pair) display() error {
	if p.Until <= time.Now().Unix() {
		return errors.New("code expired / create a new setup")
	}
	fmt.Printf("  Kharej %s   Pair TCP %d   Link TCP %d\n  Valid until %s UTC / private one-time code\n", p.IP, p.Base, p.Base+1, time.Unix(p.Until, 0).UTC().Format("15:04:05"))
	if p.Iran != "" {
		fmt.Printf("  Return TCP %s:%d   /   Reverse link %d\n", p.Iran, p.Base, p.Base+1)
	}
	fmt.Println(p.encode())
	return nil
}
func (m *menuReader) setup() error {
	header("This server")
	i, e := m.choice("Select role", "Iran    / Enter code", "Kharej  / Generate code")
	if e != nil {
		return e
	}
	if i == 2 {
		return m.foreign()
	}
	return m.iran()
}
func fresh() int {
	for i := 0; i < 32; i++ {
		n := randomPort(nil)
		if n < 10000 || n >= 65535 {
			continue
		}
		l, e := net.Listen("tcp4", fmt.Sprintf("%s:%d", wild(), n+1))
		if e == nil {
			l.Close()
			return n
		}
	}
	return 0
}
func createPair(root, ip string) (pair, error) {
	p := pair{IP: ip, Base: fresh(), Until: time.Now().Add(30 * time.Minute).Unix()}
	if p.Base == 0 {
		return p, errors.New("no available port pair")
	}
	k := filepath.Join(root, "keys")
	if e := initKeys([]string{"--dir", k}); e != nil {
		return p, e
	}
	p.Pin = readText(filepath.Join(k, "pin.txt"))
	p.Token = readText(filepath.Join(k, "token"))
	return p, persist(filepath.Join(root, "pair.json"), p)
}
func validPublic(ip string) bool {
	a := net.ParseIP(ip)
	return goodIP(ip) && !a.IsPrivate() && !(a.To4()[0] == 100 && a.To4()[1] >= 64 && a.To4()[1] < 128)
}
func (m *menuReader) iranAddress(kharej string) (string, error) {
	for {
		ip, e := m.read("  " + aqua("Iran public IPv4") + "  /  0 back   > ")
		if e != nil || ip == "0" {
			return "", e
		}
		if validPublic(ip) && ip != kharej {
			return ip, nil
		}
		fmt.Println(gold("  Enter a different public IPv4 for Iran, without a port."))
	}
}
func (m *menuReader) foreign() error {
	ip := os.Getenv("RT_PUBLIC_IP")
	if ip == "" {
		ip, _ = localRoute()
		if a := net.ParseIP(ip); a == nil || a.IsPrivate() {
			return errors.New("NAT detected / run RT_PUBLIC_IP=YOUR_PUBLIC_IPV4 /opt/reality-tunnel/reality-tunnel start")
		}
	}
	if !goodIP(ip) {
		return errors.New("invalid public IPv4")
	}
	header("Kharej / Generate code")
	fmt.Println("  " + muted("Kharej IPv4") + "  " + ip)
	iran, e := m.iranAddress(ip)
	if e != nil || iran == "" {
		return e
	}
	r, e := newRecord("portal", "")
	if e != nil {
		return e
	}
	root := filepath.Join(stateRoot, r.Name)
	if e = os.Mkdir(root, 0700); e != nil {
		return e
	}
	p, e := createPair(root, ip)
	if e != nil {
		removeCreatedFiles(r.Name)
		return e
	}
	p.Iran = iran
	if e = persist(filepath.Join(root, "pair.json"), p); e != nil {
		removeCreatedFiles(r.Name)
		return e
	}
	r.Kind = "Pending"
	r.Endpoint = p.addr("tcp")
	if e = installUnit(r, []string{"agent", "--dir", root}); e != nil {
		return e
	}
	return p.display()
}
func autoName() string {
	names := []string{"www.digikala.com", "divar.ir", "www.aparat.com", "www.microsoft.com", "www.apple.com"}
	type result struct {
		name string
		ms   float64
	}
	ch := make(chan result, len(names))
	panel("SNI  /  DNS + TCP + verified TLS from Iran")
	for _, name := range names {
		go func() {
			var d []float64
			for i := 0; i < 3; i++ {
				t := time.Now()
				c, e := tls.DialWithDialer(&net.Dialer{Timeout: 2500 * time.Millisecond}, "tcp4", name+":443", &tls.Config{ServerName: name, MinVersion: tls.VersionTLS12})
				if e != nil {
					continue
				}
				d = append(d, time.Since(t).Seconds()*1000)
				c.Close()
			}
			sort.Float64s(d)
			v := 0.0
			if len(d) >= 2 {
				v = (d[(len(d)-1)/2] + d[len(d)/2]) / 2
			}
			ch <- result{name, v}
		}()
	}
	var best result
	for range names {
		x := <-ch
		if x.ms == 0 {
			fmt.Printf("  %-26s unavailable\n", x.name)
			continue
		}
		fmt.Printf("  %-26s %7.1f ms\n", x.name, x.ms)
		if best.ms == 0 || x.ms < best.ms {
			best = x
		}
	}
	return best.name
}
func prepare(p pair, root, name string, rev bool) (selection, error) {
	a := selection{Mode: "tcp", Reverse: rev, SNI: name}
	k := filepath.Join(root, "keys")
	if e := initKeys([]string{"--dir", k, "--sni", name}); e != nil {
		return a, e
	}
	a.Pin = readText(filepath.Join(k, "pin.txt"))
	a.Session = readText(filepath.Join(k, "token"))
	if !rev {
		return a, os.WriteFile(filepath.Join(k, "pin.txt"), []byte(p.Pin), 0600)
	}
	return a, nil
}
func (p pair) arguments(a selection, root string) []string {
	ports := formatPorts(a.Ports)
	if len(a.Ports) == 0 {
		ports = "1"
	}
	args := []string{"direct-client", "--paired", "--connect", p.addr("tcp")}
	if a.Reverse {
		args = []string{"portal", "--link", fmt.Sprintf("%s:%d", wild(), p.Base+1)}
	} else if a.SNI != "" {
		args = append(args, "--sni", a.SNI)
	}
	if len(a.Ports) == 0 {
		args = append(args, "--probe-only")
		if !a.Reverse {
			args = append(args, "--warm", "0")
		}
	}
	return append(args, "--dir", filepath.Join(root, "keys"), "--control", filepath.Join(root, "speed.sock"), "--ports", ports, "--bind", wild())
}
func (p pair) trial(name string, rev bool, ticks byte) (sample, error) {
	var r sample
	root, e := os.MkdirTemp("", "rt11-")
	if e != nil {
		return r, e
	}
	defer os.RemoveAll(root)
	a, e := prepare(p, root, name, rev)
	if e != nil {
		return r, e
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	args := p.arguments(a, root)[1:]
	go func() {
		if rev {
			done <- portal(ctx, args)
		} else {
			done <- dialDirect(ctx, args)
		}
		close(done)
	}()
	defer func() { cancel(); <-done }()
	sock := filepath.Join(root, "speed.sock")
	for i := 0; i < 150; i++ {
		if _, e = os.Stat(sock); e == nil {
			break
		}
		select {
		case e := <-done:
			return r, fmt.Errorf("test start failed: %v", e)
		case <-time.After(20 * time.Millisecond):
		}
	}
	if e != nil {
		return r, e
	}
	defer p.call(selection{Mode: "pause"})
	if e = p.call(a); e != nil {
		return r, e
	}
	r, e = socketMeasure(sock, "TLS", ticks)
	r.Reverse = rev
	return r, e
}
func score(r sample) float64 {
	if r.Up <= 0 || r.Down <= 0 {
		return 0
	}
	return 2 / (1/r.Up + 1/r.Down) / (1 + r.RTT/150)
}
func (m *menuReader) iran() error {
	code, e := m.privateCode()
	if e != nil {
		return e
	}
	p, e := decodePair(code)
	if e != nil {
		return e
	}
	if e = p.begin(); e != nil {
		header("Pairing failed")
		if p.back {
			fmt.Printf("  Check Iran %s on TCP %d from %s\n", p.Iran, p.Base, p.IP)
		} else {
			fmt.Println("  Check Kharej TCP", p.addr("control"))
		}
		return e
	}
	direction := "Iran -> Kharej"
	if p.back {
		direction = "Kharej -> Iran"
	}
	fmt.Println(lime("  PAIR OK / ") + direction)
	var name string
	for {
		name, e = m.read("  SNI  /  Enter = compare 5 sites  /  - = off   > ")
		if e != nil {
			return e
		}
		if name == "-" {
			name = ""
			break
		}
		if name == "" {
			name = autoName()
			if name == "" {
				fmt.Println("  No verified site / enter a name or -")
				continue
			}
		}
		name, e = normalizeSNI(name)
		if e == nil && name != "" {
			break
		}
		fmt.Println("  Enter a DNS name")
	}
	return m.compare(p, name)
}
func (m *menuReader) compare(p pair, name string) error {
	var e error
	var rr [2]sample
	var fail [2]string
	best := -1
	for i := range rr {
		if tty {
			drawBench(p, name, i, rr, fail, best)
		} else {
			fmt.Println("  Testing", routes[i])
		}
		fmt.Println(muted("  Up to 512 MiB total + overhead"))
		prev := log.Writer()
		log.SetOutput(io.Discard)
		rr[i], e = p.trial(name, i == 1, 20)
		log.SetOutput(prev)
		if e != nil || score(rr[i]) <= 0 {
			fail[i] = "no throughput"
			if e != nil {
				fail[i] = e.Error()
			}
			rr[i] = sample{}
			continue
		}
		if best < 0 || score(rr[i]) > score(rr[best]) {
			best = i
		}
	}
	var id int
	for {
		drawBench(p, name, 2, rr, fail, best)
		if best < 0 {
			for i, msg := range fail {
				fmt.Println("  " + routes[i] + "  " + strconv.QuoteToASCII(msg))
			}
			return errors.New("no usable route / verify Link TCP on Kharej for Direct and Iran for Reverse")
		}
		raw, err := m.read("  " + aqua("Route ID") + "  /  D details  /  0 back   > ")
		if err != nil || raw == "0" {
			return err
		}
		if raw == "D" || raw == "d" {
			header("Diagnostics")
			for i, msg := range fail {
				fmt.Println("  " + aqua(routes[i]))
				if msg != "" {
					fmt.Println("  " + strconv.QuoteToASCII(msg))
				} else {
					drawRate(rr[i])
				}
			}
			if _, err = m.read("  Enter to return "); err != nil {
				return err
			}
			continue
		}
		id, err = strconv.Atoi(raw)
		if err == nil && id >= 1 && id <= 2 && score(rr[id-1]) > 0 {
			break
		}
		if _, err = m.read("  Select an available ID. Enter to retry "); err != nil {
			return err
		}
	}
	header("Customer ports")
	fmt.Printf("  %s   %s\n", lime(routes[id-1]+" / TCP/TLS"), muted(p.IP))
	drawRate(rr[id-1])
	line()
	var ports []int
	for {
		raw, e := m.read("  Public Iran ports  /  e.g. 443,6009\n  › ")
		if e != nil {
			return e
		}
		ports, e = parsePorts(raw)
		if e != nil || len(ports) == 0 {
			fmt.Println("  Enter 1-64 distinct ports from 1 to 65535")
			continue
		}
		ok := true
		for _, v := range ports {
			if v == p.Base || v == p.Base+1 {
				fmt.Println("  Reserved", v)
				ok = false
				break
			}
			l, e := net.Listen("tcp4", wild()+":"+strconv.Itoa(v))
			if e != nil {
				fmt.Println("  Iran", e)
				ok = false
				break
			}
			l.Close()
		}
		if ok {
			break
		}
	}
	if sandboxDemo {
		return demoCommit(p, id == 2, name, ports)
	}
	r, e := newRecord("bridge", p.addr("tcp"))
	if e != nil {
		return e
	}
	root := filepath.Join(stateRoot, r.Name)
	if e = os.Mkdir(root, 0700); e != nil {
		return e
	}
	a, e := prepare(p, root, name, id == 2)
	if e != nil {
		removeCreatedFiles(r.Name)
		return e
	}
	a.Ports = ports
	r.Kind = a.label()
	r.Entry = true
	r.SNI = name
	r.Ports = formatPorts(ports)
	if e = persist(filepath.Join(root, "first-run.json"), reading{Sample: rr[id-1], At: time.Now()}); e != nil {
		removeCreatedFiles(r.Name)
		return e
	}
	orig := p
	p.Token = editKey(a)
	if e = persist(filepath.Join(root, "client.json"), plan{p, a}); e != nil {
		return e
	}
	if e = installUnit(r, []string{"client", root}); e != nil {
		return e
	}
	if e = orig.call(a); e != nil {
		return fmt.Errorf("commit not confirmed / check status on both servers before retrying: %w", e)
	}
	fmt.Println(lime("  Paired  /  ") + r.Kind + "   " + r.Ports)
	fmt.Println("  Kharej services must listen on 127.0.0.1 at these ports.")
	return nil
}
