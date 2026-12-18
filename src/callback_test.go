package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBack(t *testing.T) {
	root := t.TempDir()
	p, e := createPair(root, "127.0.0.1")
	if e != nil {
		t.Fatal(e)
	}
	p.Iran = "127.0.0.2"
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), bindKey{}, p.IP))
	defer cancel()
	go runAgent(ctx, p, root, "127.0.0.1")
	time.Sleep(150 * time.Millisecond)
	p.back = true
	if e = p.call(selection{Mode: "pause"}); e != nil {
		t.Fatal(e)
	}
	for _, rev := range []bool{false, true} {
		s, e := p.trial("", rev, 10)
		if e != nil || score(s) <= 0 {
			t.Fatal(e, s)
		}
	}
	orig := p.Pin
	p.Pin = strings.Repeat("0", 64)
	if e = p.call(selection{Mode: "pause"}); e == nil || !strings.Contains(e.Error(), "pin") {
		t.Fatal(e)
	}
	p.Pin = orig
	dir := t.TempDir()
	a, e := prepare(p, dir, "test.example.org", true)
	if e != nil {
		t.Fatal(e)
	}
	a.Ports = []int{fresh()}
	if a.Ports[0] == p.Base || a.Ports[0] == p.Base+1 {
		a.Ports[0] = fresh()
	}
	if e = persist(filepath.Join(dir, "client.json"), plan{p, a}); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(dir, "first-run.json"), []byte("{}"), 0600)
	go client(ctx, dir)
	time.Sleep(200 * time.Millisecond)
	if e = p.call(a); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(root, "selected.json")); e != nil {
		t.Fatal(e)
	}
	if _, e = socketMeasure(filepath.Join(dir, "speed.sock"), "TLS", 10); e != nil {
		t.Fatal(e)
	}
}
func TestFallbackDialFailure(t *testing.T) {
	root := t.TempDir()
	p, e := createPair(root, "127.0.0.1")
	if e != nil {
		t.Fatal(e)
	}
	p.Iran = "127.0.0.2"
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), bindKey{}, p.IP))
	defer cancel()
	cert, e := tls.LoadX509KeyPair(root+"/keys/cert.pem", root+"/keys/key.pem")
	if e != nil {
		t.Fatal(e)
	}
	go p.offer(ctx, func(raw net.Conn) {
		c := tls.Server(raw, &tls.Config{Certificates: []tls.Certificate{cert}})
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		var b [2048]byte
		if _, e := c.Read(b[:]); e == nil {
			c.Write([]byte("{}\n"))
		}
	})
	if e = p.begin(); e != nil || !p.back {
		t.Fatal(e, p.back)
	}
}

func TestIranPrompt(t *testing.T) {
	m := menuReader{input: bufio.NewScanner(strings.NewReader("bad\n127.0.0.1\n10.0.0.1\n213.183.63.232\n109.95.70.219\n0\n"))}
	ip, e := m.iranAddress("213.183.63.232")
	if e != nil || ip != "109.95.70.219" {
		t.Fatal(e, ip)
	}
	v, e := m.iranAddress("213.183.63.232")
	if e != nil || v != "" {
		t.Fatal(e, v)
	}
	p, e := createPair(t.TempDir(), "213.183.63.232")
	if e != nil {
		t.Fatal(e)
	}
	p.Iran = ip
	q, e := decodePair(p.encode())
	if e != nil || q.Iran != ip {
		t.Fatal(e)
	}
}
