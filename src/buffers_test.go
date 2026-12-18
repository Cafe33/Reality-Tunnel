package main

import (
	"testing"
)

func TestScratch(t *testing.T) {
	b := acquireScratch()
	defer b.put()
	if len(*b.p) != 4096 {
		t.Fatal("initial size")
	}
	b.adjust(4096)
	b.adjust(4096)
	if len(*b.p) != copyBytes {
		t.Fatal("growth")
	}
	for range 16 {
		b.adjust(300)
	}
	if len(*b.p) != 4096 || largeInUse.Load() != 0 {
		t.Fatal("release")
	}
}
