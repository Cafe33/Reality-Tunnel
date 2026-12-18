package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"

	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLinks(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{"TLS"} {
			t.Run(fmt.Sprintf("direct=%v/%s", direct, mode), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				dir := t.TempDir() + "/keys"
				if e := initKeys([]string{"--dir", dir, "--sni", "test.example.org"}); e != nil {
					t.Fatal(e)
				}
				var calls atomic.Int32
				var ports []string
				for i := 0; i < 2; i++ {
					l, e := net.Listen("tcp4", "127.0.0.1:0")
					if e != nil {
						t.Fatal(e)
					}
					defer l.Close()
					ports = append(ports, strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
					go func() {
						for {
							c, e := l.Accept()
							if e != nil {
								return
							}
							calls.Add(1)
							go func() { defer c.Close(); io.Copy(c, c) }()
						}
					}()
				}
				probe, e := net.Listen("tcp4", "127.0.0.1:0")
				if e != nil {
					t.Fatal(e)
				}
				addr := probe.Addr().String()
				probe.Close()
				sa := []string{"--dir", dir, "--ports", strings.Join(ports, ","), "--link", addr}
				ca := []string{"--dir", dir, "--ports", strings.Join(ports, ","), "--connect", addr, "--sni", "test.example.org"}
				server, client := portal, bridge
				if direct {
					server, client = serveDirect, dialDirect
					ca = append(ca, "--bind", "127.0.0.2")
				} else {
					sa = append(sa, "--bind", "127.0.0.2")
				}
				sock := filepath.Join(t.TempDir(), "speed.sock")
				defer os.Remove(sock)
				if direct {
					ca = append(ca, "--control", sock)
				} else {
					sa = append(sa, "--control", sock)
				}
				errs := make(chan error, 16)
				go func() { errs <- server(ctx, sa) }()
				time.Sleep(100 * time.Millisecond)
				go func() { errs <- client(ctx, ca) }()
				// Local control socket is published after all TCP listeners are bound.
				deadline := time.Now().Add(5 * time.Second)
				for {
					if _, err := os.Stat(sock); err == nil {
						break
					}
					select {
					case e := <-errs:
						t.Fatalf("service startup: %v", e)
					default:
					}
					if time.Now().After(deadline) {
						t.Fatal("listener startup timeout")
					}
					time.Sleep(10 * time.Millisecond)
				}
				time.Sleep(450 * time.Millisecond)
				var wg sync.WaitGroup
				for i := 0; i < 8; i++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						c, e := net.DialTimeout("tcp4", "127.0.0.2:"+ports[i%2], time.Second)
						if e != nil {
							errs <- e
							return
						}
						defer c.Close()
						c.SetDeadline(time.Now().Add(6 * time.Second))
						b := bytes.Repeat([]byte{byte(i + 1)}, 262144)
						if _, e = c.Write(b); e != nil {
							errs <- e
							return
						}
						c.(*net.TCPConn).CloseWrite()
						got, e := io.ReadAll(c)
						if e != nil || !bytes.Equal(b, got) {
							errs <- fmt.Errorf("read %d: %v", len(got), e)
						}
					}()
				}
				wg.Wait()
				select {
				case e := <-errs:
					t.Fatalf("link error: %v", e)
				default:
				}
				for end := time.Now().Add(10 * time.Second); ; {
					if _, e := os.Stat(filepath.Join(filepath.Dir(sock), "first-run.json")); e == nil {
						break
					}
					if time.Now().After(end) {
						t.Fatal("no automatic result")
					}
					time.Sleep(50 * time.Millisecond)
				}
				var result reading
				raw, _ := os.ReadFile(filepath.Join(filepath.Dir(sock), "first-run.json"))
				if json.Unmarshal(raw, &result) != nil || result.Sample.Down <= 0 || result.Sample.Up <= 0 {
					t.Fatal("automatic speed", result)
				}
				if v, e := socketMeasure(sock, "TLS", 5); e != nil || v.Up <= 0 || v.Down <= 0 {
					t.Fatal(v, e)
				}
				if calls.Load() != 8 {
					t.Errorf("customer backend calls %d, want 8", calls.Load())
				}
				for len(errs) > 0 {
					t.Errorf("unexpected result: %v", <-errs)
				}
			})
		}
	}
}

func TestLimits(t *testing.T) {
	for _, v := range []string{"0", "1:0", "0:6009", "65536", "80,80"} {
		if _, e := parseMappings(v); e == nil {
			t.Errorf("invalid port accepted: %s", v)
		}
	}
}

func TestLateBackend(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := filepath.Join(t.TempDir(), "keys")
	if e := initKeys([]string{"--dir", dir, "--sni", "test.example.org"}); e != nil {
		t.Fatal(e)
	}
	dest, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	address := dest.Addr().String()
	_, port, _ := net.SplitHostPort(address)
	probe, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	link := probe.Addr().String()
	probe.Close()
	dest.Close()
	sock := filepath.Join(t.TempDir(), "speed.sock")
	errs := make(chan error, 2)
	go func() {
		errs <- portal(ctx, []string{"--dir", dir, "--link", link, "--bind", "127.0.0.2", "--control", sock, "--ports", port})
	}()
	go func() {
		errs <- bridge(ctx, []string{"--dir", dir, "--connect", link, "--ports", port, "--sni", "test.example.org"})
	}()
	for end := time.Now().Add(10 * time.Second); ; {
		select {
		case e := <-errs:
			t.Fatal(e)
		default:
		}
		b, e := os.ReadFile(filepath.Join(filepath.Dir(sock), "first-run.json"))
		if e == nil {
			var x reading
			if json.Unmarshal(b, &x) != nil || x.Sample.Down <= 0 || x.Sample.Up <= 0 {
				t.Fatal(x)
			}
			break
		}
		if time.Now().After(end) {
			t.Fatal("offline target prevented speed test")
		}
		time.Sleep(50 * time.Millisecond)
	}
	c, e := net.DialTimeout("tcp4", "127.0.0.2:"+port, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	c.SetDeadline(time.Now().Add(6 * time.Second))
	c.Write([]byte("test"))
	_, e = c.Read(make([]byte, 1))
	c.Close()
	if e == nil || os.IsTimeout(e) {
		t.Fatal("offline target did not close", e)
	}
	live, e := net.Listen("tcp4", address)
	if e != nil {
		t.Fatal(e)
	}
	defer live.Close()
	go func() {
		peer, e := live.Accept()
		if e == nil {
			defer peer.Close()
			io.Copy(peer, peer)
		}
	}()
	c, e = net.DialTimeout("tcp4", "127.0.0.2:"+port, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(6 * time.Second))
	c.Write([]byte("live"))
	got := make([]byte, 4)
	if _, e = io.ReadFull(c, got); e != nil || string(got) != "live" {
		t.Fatal(e, string(got))
	}
}
