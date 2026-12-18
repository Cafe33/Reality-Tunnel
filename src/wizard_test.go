package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWizard(t *testing.T) {
	for _, rev := range []bool{false, true} {
		func() {
			root := t.TempDir()
			p, e := createPair(root, "127.0.0.1")
			if e != nil {
				t.Fatal(e)
			}
			ctx, c := context.WithCancel(context.Background())
			defer c()
			go runAgent(ctx, p, root, "127.0.0.1")
			time.Sleep(150 * time.Millisecond)
			for _, r := range []bool{false, true} {
				s, e := p.trial("test.example.org", r, 10)
				if e != nil || score(s) <= 0 {
					t.Fatalf("%v %v", s, e)
				}
			}
			dir := t.TempDir()
			a, e := prepare(p, dir, "test.example.org", rev)
			if e != nil {
				t.Fatal(e)
			}
			a.Ports = []int{6009}
			if e = persist(filepath.Join(dir, "client.json"), plan{p, a}); e != nil {
				t.Fatal(e)
			}
			os.WriteFile(filepath.Join(dir, "first-run.json"), []byte("{}"), 0600)
			go client(ctx, dir)
			time.Sleep(180 * time.Millisecond)
			if e = p.call(a); e != nil {
				t.Fatal(e)
			}
			if e = p.call(selection{Mode: "pause"}); e == nil {
				t.Fatal("code replay")
			}
			p.Token = editKey(a)
			a.SNI = "changed.example.org"
			a.Ports = []int{6009, 6010}
			if e = p.call(a); e != nil {
				t.Fatal(e)
			}
			if _, e = socketMeasure(filepath.Join(dir, "speed.sock"), "TLS", 10); e != nil {
				t.Fatal(e)
			}
		}()
		time.Sleep(100 * time.Millisecond)
	}
}
