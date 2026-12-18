package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strconv"
	"time"
)

type bindKey struct{}

var pilotOnly bool

func controlBind(ctx context.Context) string {
	if ip, ok := ctx.Value(bindKey{}).(string); ok {
		return ip
	}
	return wild()
}
func (p pair) offer(ctx context.Context, handle func(net.Conn)) {
	addr := net.JoinHostPort(p.Iran, strconv.Itoa(p.Base))
	d := net.Dialer{Timeout: 2500 * time.Millisecond}
	if ip, ok := ctx.Value(bindKey{}).(string); ok {
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(ip)}
	}
	wait := time.Second
	for ctx.Err() == nil && time.Now().Unix() < p.Until {
		raw, e := d.DialContext(ctx, "tcp4", addr)
		if e == nil {
			handle(raw)
			wait = 250 * time.Millisecond
		} else {
			wait = min(3*time.Second, wait+500*time.Millisecond)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
func (p pair) receive(d tls.Dialer) (net.Conn, error) {
	ip := "0.0.0.0"
	if net.ParseIP(p.Iran).IsLoopback() {
		ip = p.Iran
	}
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.ParseIP(ip), Port: p.Base})
	if e != nil {
		return nil, e
	}
	defer l.Close()
	deadline := time.Now().Add(14 * time.Second)
	l.SetDeadline(deadline)
	for {
		raw, e := l.AcceptTCP()
		if e != nil {
			return nil, fmt.Errorf("no callback to Iran TCP %d from %s: %w", p.Base, p.IP, e)
		}
		if !raw.RemoteAddr().(*net.TCPAddr).IP.Equal(net.ParseIP(p.IP)) {
			raw.Close()
			continue
		}
		c := tls.Client(raw, d.Config)
		c.SetDeadline(time.Now().Add(4 * time.Second))
		if e = c.Handshake(); e != nil {
			c.Close()
			return nil, fmt.Errorf("callback TLS: %w", e)
		}
		return c, nil
	}
}
func (p *pair) begin() error {
	init := selection{Mode: "pause"}
	e := p.call(init)
	if e == nil {
		return nil
	}
	var op *net.OpError
	if p.back || p.Iran == "" || !errors.As(e, &op) || op.Op != "dial" {
		return e
	}
	fmt.Printf("  Direct TCP failed / %v\n  Waiting for Kharej -> Iran TCP %d\n", e, p.Base)
	p.back = true
	return p.call(init)
}
func pilot(ctx context.Context, args []string) error {
	pilotOnly = true
	if len(args) == 3 && args[0] == "kharej" {
		if !goodIP(args[1]) || !goodIP(args[2]) {
			return errors.New("need Kharej and Iran IPv4")
		}
		root, e := os.MkdirTemp("", "rt112-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(root)
		p, e := createPair(root, args[1])
		if e != nil {
			return e
		}
		p.Iran = args[2]
		p.Until = time.Now().Add(10 * time.Minute).Unix()
		if e = p.display(); e != nil {
			return e
		}
		fmt.Printf("  Callback -> %s:%d / 10 min / Ctrl+C to stop\n", p.Iran, p.Base)
		return runAgent(ctx, p, root, "127.0.0.1")
	}
	if len(args) != 1 || (args[0] != "iran" && args[0] != "iran-back") {
		return errors.New("use kharej KHAREJ_IP IRAN_IP or iran")
	}
	m := menuReader{input: bufio.NewScanner(os.Stdin)}
	raw, e := m.privateCode()
	if e != nil {
		return e
	}
	p, e := decodePair(raw)
	if e != nil {
		return e
	}
	if !goodIP(p.Iran) {
		return errors.New("use a fresh test code")
	}
	if args[0] == "iran-back" {
		p.back = true
	}
	if e = p.begin(); e != nil {
		return e
	}
	dir := "Iran -> Kharej"
	if p.back {
		dir = "Kharej -> Iran"
	}
	fmt.Println(lime("  PAIR OK / ") + dir)
	fmt.Println("  Test only / no customer ports / up to 64 MiB + overhead")
	log.SetOutput(io.Discard)
	count := 0
	for i, label := range routes {
		fmt.Println(aqua("  " + label))
		r, e := p.trial("", i == 1, 10)
		if e != nil {
			fmt.Println("  Failed", e)
			continue
		}
		drawRate(r)
		count++
	}
	if count == 0 {
		return errors.New("pairing succeeded but neither link passed")
	}
	fmt.Printf("  %d/2 passed / pairing %s\n", count, dir)
	return nil
}
