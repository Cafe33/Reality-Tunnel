package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"

	"syscall"
	"time"
)

var speedSlots = make(chan struct{}, 1)

func speedTarget(c net.Conn) {
	defer c.Close()
	select {
	case speedSlots <- struct{}{}:
		defer func() { <-speedSlots }()
	default:
		putByte(c, targetBusy)
		return
	}
	c.SetDeadline(time.Now().Add(6 * time.Second))
	if putByte(c, targetOK) != nil {
		return
	}
	if b, e := readByte(c); e == nil && b == 33 {
		serveSampleBody(c, "tls")
	}
}
func localControl(path string) (net.Listener, error) {
	if f, e := os.Lstat(path); e == nil {
		if f.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("control path is not a socket")
		}
		c, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			c.Close()
			return nil, errors.New("control already active")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	}
	l, e := net.Listen("unix", path)
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(path, 0600); e != nil {
		l.Close()
		return nil, e
	}
	return l, nil
}

type sample struct {
	Reverse       bool
	Mode, Path    string
	RTT, Down, Up float64
}

func batchLimit(ticks byte) int {
	if ticks == 60 {
		return 16384
	}
	if ticks <= 10 {
		return 256
	}
	return 2048
}
func sendBatch(c net.Conn, ticks byte) error {
	d := time.Duration(ticks) * 100 * time.Millisecond
	block := make([]byte, 65537)
	block[0] = 1
	end := time.Now().Add(d)
	for n := 0; n < batchLimit(ticks) && time.Now().Before(end); n++ {
		if _, e := c.Write(block); e != nil {
			return e
		}
	}
	return putByte(c, 0)
}
func receiveBatch(c net.Conn, ticks byte) (float64, error) {
	buf := make([]byte, 65536)
	t := time.Now()
	for n := 0; n <= batchLimit(ticks); n++ {
		b, e := readByte(c)
		if e != nil {
			return 0, e
		}
		if b == 0 && n > 0 {
			return float64(n) * 65536 * 8 / 1e6 / time.Since(t).Seconds(), nil
		}
		if b != 1 {
			return 0, errors.New("bad probe frame")
		}
		if _, e = io.ReadFull(c, buf); e != nil {
			return 0, e
		}
	}
	return 0, errors.New("probe limit")
}
func serveSampleBody(c net.Conn, m string) {
	c.SetDeadline(time.Now().Add(22 * time.Second))
	if putByte(c, 0) != nil {
		return
	}
	for i := 0; i < 3; i++ {
		v, e := readByte(c)
		if e != nil || putByte(c, v) != nil {
			return
		}
	}
	ms, e := readByte(c)
	if e != nil || ms < 1 || ms > 30 && ms != 60 {
		return
	}
	if sendBatch(c, ms) != nil {
		return
	}
	if v, e := readByte(c); e != nil || v != 9 || putByte(c, 9) != nil {
		return
	}
	rate, e := receiveBatch(c, ms)
	if e == nil {
		binary.Write(c, binary.BigEndian, rate)
	}
}
func exchange(c net.Conn, r sample, ticks byte) (sample, error) {
	_, e := readByte(c)
	if e != nil {
		return r, e
	}
	a := []float64{}
	for i := byte(1); i <= 3; i++ {
		t := time.Now()
		if e = putByte(c, i); e != nil {
			return r, e
		}
		v, e := readByte(c)
		if e != nil || v != i {
			return r, fmt.Errorf("echo failed: %v", e)
		}
		a = append(a, float64(time.Since(t).Microseconds())/1000)
	}
	sort.Float64s(a)
	r.RTT = a[1]
	if ticks == 0 {
		return r, nil
	}
	if e = putByte(c, ticks); e != nil {
		return r, e
	}
	r.Down, e = receiveBatch(c, ticks)
	if e != nil {
		return r, e
	}
	if e = putByte(c, 9); e != nil {
		return r, e
	}
	if v, e := readByte(c); e != nil || v != 9 {
		return r, errors.New("upload not ready")
	}
	if e = sendBatch(c, ticks); e != nil {
		return r, e
	}
	e = binary.Read(c, binary.BigEndian, &r.Up)
	return r, e
}
func socketMeasure(path, mode string, ticks byte) (sample, error) {
	r := sample{Mode: mode, Path: mode, Reverse: true}
	c, e := net.DialTimeout("unix", path, time.Second)
	if e != nil {
		return r, e
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(29 * time.Second))
	if e = putByte(c, 33); e != nil {
		return r, e
	}
	return exchange(c, r, ticks)
}

type reading struct {
	Sample  sample
	At      time.Time
	Problem string
}

func runInitial(sock string) {

	go func() {
		path := filepath.Join(filepath.Dir(sock), "first-run.json")
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			return
		}
		time.Sleep(650 * time.Millisecond)
		var r reading
		for j := 0; j < 3; j++ {
			v, e := socketMeasure(sock, "TLS", 10)
			if e == nil {
				r.Sample = v
				r.Problem = ""
				break
			}
			r.Problem = e.Error()
			time.Sleep(time.Second)
		}
		r.At = time.Now()
		b, _ := json.Marshal(r)
		if os.WriteFile(path+".tmp", b, 0600) == nil {
			os.Rename(path+".tmp", path)
		}
	}()
}
func measureUnit(name string, ticks byte) error {
	if !unitID.MatchString(name) {
		return errors.New("invalid tunnel")
	}
	panel("TCP / TLS   •   Live measurement")
	fmt.Println(muted("  Waiting for receiver totals ..."))
	s, e := socketMeasure(filepath.Join(stateRoot, name, "speed.sock"), "TLS", ticks)
	if e == nil {
		drawRate(s)
		b, err := json.Marshal(reading{Sample: s, At: time.Now()})
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(stateRoot, name, "latest.json"), b, 0600)
	}
	return e
}
