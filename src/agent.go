package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type pair struct {
	IP, Pin, Token string
	Iran           string
	back           bool
	Base           int
	Until          int64
}
type readyKey struct{}
type activeKey struct{}
type selection struct {
	Reverse        bool
	Peer, Pin, SNI string
	Session        string
	Mode           string
	Ports          []int
}
type request struct {
	Key    string
	Select selection
}
type response struct{ Error, Note string }

func readText(f string) string { b, _ := os.ReadFile(f); return strings.TrimSpace(string(b)) }
func (p pair) encode() string {
	b, _ := json.Marshal(p)
	return "RT11." + base64.RawURLEncoding.EncodeToString(b)
}
func goodIP(s string) bool {
	a, e := netip.ParseAddr(s)
	return e == nil && a.Is4() && a.IsGlobalUnicast() && !a.IsLoopback()
}
func decodePair(s string) (pair, error) {
	var p pair
	if len(s) > 2048 || !strings.HasPrefix(s, "RT11.") {
		return p, errors.New("expected RT11 code")
	}
	raw, e := base64.RawURLEncoding.DecodeString(s[5:])
	if e != nil {
		return p, e
	}
	if e = json.Unmarshal(raw, &p); e != nil {
		return p, e
	}
	hash, h := hex.DecodeString(p.Pin)
	key, k := base64.RawURLEncoding.DecodeString(p.Token)
	if h != nil || len(hash) != 32 || k != nil || len(key) != 32 || (!goodIP(p.IP) && !(sandboxDemo && p.IP == "127.0.0.1")) || p.Base < 10000 || p.Base > 65534 {
		return p, errors.New("invalid pairing fields")
	}
	if p.Iran != "" && (!validPublic(p.Iran) || p.Iran == p.IP) {
		return p, errors.New("invalid Iran address")
	}
	if time.Now().Unix() > p.Until {
		return p, errors.New("code expired. Create a new code")
	}
	return p, nil
}
func (p pair) addr(m string) string {
	ip, port := p.IP, p.Base+1
	if m == "control" {
		port = p.Base
	}
	return net.JoinHostPort(ip, strconv.Itoa(port))
}
func (p pair) call(s selection) error {
	d := clientTLS(p.Pin, "")
	var c net.Conn
	var e error
	if p.back {
		c, e = p.receive(d)
	} else {
		c, e = d.Dial("tcp4", p.addr("control"))
	}
	if e != nil {
		return e
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(16 * time.Second))
	if e = json.NewEncoder(c).Encode(request{p.Token, s}); e != nil {
		return e
	}
	var answer response
	if e = json.NewDecoder(io.LimitReader(c, 2048)).Decode(&answer); e != nil {
		return e
	}
	if answer.Error != "" {
		return errors.New(answer.Error)
	}
	return nil
}
func persist(f string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.WriteFile(f+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(f+".tmp", f)
}

type live struct {
	stop context.CancelFunc
	done chan error
}

func (l *live) close() {
	if l != nil {
		l.stop()
		<-l.done
	}
}
func (p pair) launch(ctx context.Context, s selection, root, host string) (*live, error) {
	secret, e := base64.RawURLEncoding.DecodeString(s.Session)
	pin, h := hex.DecodeString(s.Pin)
	_, n := normalizeSNI(s.SNI)
	if s.Mode != "tcp" || n != nil || h != nil || len(pin) != 32 || e != nil || len(secret) != 32 || s.Session == p.Token {
		return nil, errors.New("invalid session")
	}
	args := []string{"--dir", filepath.Join(root, "keys")}
	if len(s.Ports) == 0 || sandboxDemo {
		args = append(args, "--ports", "1")
		if !s.Reverse {
			args = append(args, "--probe-only")
		}
	} else {
		if _, e := portList(s.Ports); e != nil {
			return nil, e
		}
		for _, v := range s.Ports {
			if v == p.Base || v == p.Base+1 {
				return nil, errors.New("reserved link port")
			}
		}
		args = append(args, "--ports", formatPorts(s.Ports))
	}
	ctx, stop := context.WithCancel(context.WithValue(ctx, activeKey{}, s))
	l := &live{stop, make(chan error, 1)}
	ready := make(chan struct{})
	if s.Reverse {
		args = append(args, "--connect", net.JoinHostPort(s.Peer, strconv.Itoa(p.Base+1)), "--sni", s.SNI)
		go func() { l.done <- bridge(context.WithValue(ctx, readyKey{}, ready), args) }()
	} else {
		args = append(args, "--link", fmt.Sprintf("%s:%d", wild(), p.Base+1))
		go func() { l.done <- servePrepared(ctx, args, ready) }()
	}
	select {
	case <-ready:
		return l, nil
	case e := <-l.done:
		stop()
		if e == nil {
			e = errors.New("stopped")
		}
		return nil, e
	case <-time.After(5 * time.Second):
		stop()
		return nil, errors.New("link not ready")
	}
}
func agent(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("agent", flag.ContinueOnError)
	dir := fs.String("dir", "", "agent state")
	if e := fs.Parse(args); e != nil {
		return e
	}
	root := *dir
	var p pair
	if e := json.Unmarshal([]byte(readText(filepath.Join(root, "pair.json"))), &p); e != nil {
		return e
	}
	host := "127.0.0.1"
	return runAgent(ctx, p, root, host)
}
func runAgent(ctx context.Context, p pair, root, host string) error {
	return servePair(ctx, p, root, host)
}
func servePair(ctx context.Context, p pair, root, host string) error {
	cert, e := tls.LoadX509KeyPair(filepath.Join(root, "keys", "cert.pem"), filepath.Join(root, "keys", "key.pem"))
	if e != nil {
		return e
	}
	l, e := net.Listen("tcp4", fmt.Sprintf("%s:%d", controlBind(ctx), p.Base))
	if e != nil {
		return e
	}
	defer l.Close()
	defer closeOnCancel(ctx, l)()
	deadline := time.Unix(p.Until, 0)
	state := filepath.Join(root, "selected.json")
	var current selection
	var active *live
	if b, err := os.ReadFile(state); err == nil {
		if err = json.Unmarshal(b, &current); err != nil {
			return err
		}
		active, e = p.launch(ctx, current, root, host)
		if e != nil {
			return e
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	var expire *time.Timer
	if active == nil {
		expire = time.AfterFunc(time.Until(deadline), func() { l.Close() })
		defer expire.Stop()
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	defer func() { active.close() }()
	// Bound TLS handshakes, serialize authenticated reconfiguration only.
	type incoming struct {
		c   net.Conn
		cmd selection
		key string
	}
	inputs := make(chan incoming)
	slots := make(chan struct{}, 12)
	handshake, finish := context.WithCancel(ctx)
	defer finish()
	callback, stopBack := context.WithCancel(handshake)
	defer stopBack()
	handle := func(raw net.Conn) {
		c := tls.Server(raw, cfg)
		c.SetDeadline(time.Now().Add(6 * time.Second))
		var req request
		if json.NewDecoder(io.LimitReader(c, 2048)).Decode(&req) != nil {
			c.Close()
			return
		}
		select {
		case inputs <- incoming{c, req.Select, req.Key}:
		case <-handshake.Done():
			c.Close()
		}
	}
	pendingPair := active == nil
	go func() {
		defer close(inputs)
		var pending sync.WaitGroup
		defer pending.Wait()
		defer stopBack()
		if pendingPair && p.Iran != "" {
			pending.Add(1)
			go func() { defer pending.Done(); p.offer(callback, handle) }()
		}
		for {
			raw, e := l.Accept()
			if e != nil {
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				raw.Close()
				continue
			}
			pending.Add(1)
			go func() { defer func() { <-slots; pending.Done() }(); handle(raw) }()
		}
	}()
	for in := range inputs {
		in.c.SetDeadline(time.Now().Add(14 * time.Second))
		s := in.cmd
		if pilotOnly && len(s.Ports) > 0 {
			in.c.Close()
			continue
		}
		editing := len(current.Ports) > 0
		expected := p.Token
		if editing {
			expected = editKey(current)
		}
		if subtle.ConstantTimeCompare([]byte(in.key), []byte(expected)) != 1 || (!editing && time.Now().After(deadline)) {
			in.c.Close()
			continue
		}
		if editing && (len(s.Ports) == 0 || s.Mode != "tcp" || s.Session != current.Session || s.Pin != current.Pin || s.Reverse != current.Reverse) {
			json.NewEncoder(in.c).Encode(response{Error: "invalid edit"})
			in.c.Close()
			continue
		}

		s.Peer, _, _ = net.SplitHostPort(in.c.RemoteAddr().String())
		if p.Iran != "" && s.Peer != p.Iran {
			json.NewEncoder(in.c).Encode(response{Error: "Iran source IP differs from setup"})
			in.c.Close()
			continue
		}
		active.close()
		active = nil
		var reply response
		if s.Mode != "pause" {
			for attempt := 0; attempt < 5; attempt++ {
				active, e = p.launch(ctx, s, root, host)
				var op *net.OpError
				if e == nil || !errors.As(e, &op) || op.Op != "listen" {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if e != nil {
				reply.Error = e.Error()
			} else if len(s.Ports) > 0 {
				if e = persist(filepath.Join(root, "selected.json"), s); e != nil {
					active.close()
					active = nil
					reply.Error = e.Error()
				}
			}
		}
		committed := reply.Error == "" && active != nil && len(s.Ports) > 0
		if committed {
			stopBack()
			if expire != nil {
				expire.Stop()
			}
			current = s
			log.Printf("Paired / %s / ports %v / SNI %s", s.label(), s.Ports, s.SNI)
		} else if editing {
			active, e = p.launch(ctx, current, root, host)
			if e != nil {
				in.c.Close()
				return e
			}
		}
		json.NewEncoder(in.c).Encode(reply)
		in.c.Close()
	}
	return nil
}
func editKey(a selection) string {
	h := hmac.New(sha256.New, []byte(a.Session))
	h.Write([]byte("RT11/edit"))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func localRoute() (string, error) {
	c, e := net.Dial("udp4", "192.0.2.1:9")
	if e != nil {
		return "", e
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String(), nil
}
func clientTLS(pin, name string) tls.Dialer {
	return tls.Dialer{NetDialer: &net.Dialer{Timeout: 4 * time.Second}, Config: &tls.Config{
		MinVersion: tls.VersionTLS13, ServerName: name, InsecureSkipVerify: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) < 1 {
				return errors.New("certificate missing")
			}
			x := s.PeerCertificates[0]
			sum := sha256.Sum256(x.Raw)
			want, e := hex.DecodeString(pin)
			if e != nil || subtle.ConstantTimeCompare(want, sum[:]) != 1 || time.Now().Before(x.NotBefore) || time.Now().After(x.NotAfter) {
				return errors.New("certificate pin or date invalid")
			}
			return nil
		}}}
}
