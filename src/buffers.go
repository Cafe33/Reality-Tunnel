package main

import (
	"sync/atomic"
)

// Bound live large scratch buffers, independent of connection count.
var largeInUse atomic.Int64

const largeBudget = 16 << 20

type scratch struct {
	p         *[]byte
	hot, cold int
}

func acquireScratch() scratch { return scratch{p: smallBuffers.Get().(*[]byte)} }
func (s *scratch) put() {
	if len(*s.p) == copyBytes {
		relayBuffers.Put(s.p)
		largeInUse.Add(-int64(copyBytes))
	} else {
		smallBuffers.Put(s.p)
	}
	s.p = nil
}
func (s *scratch) adjust(n int) {
	if len(*s.p) == copyBytes {
		if n <= 2048 {
			s.cold++
		} else {
			s.cold = 0
		}
		if s.cold >= 16 {
			s.put()
			*s = acquireScratch()
		}
		return
	}
	if n < 3072 {
		s.hot = 0
		return
	}
	s.hot++
	if s.hot < 2 {
		return
	}
	s.hot = 0
	if largeInUse.Add(int64(copyBytes)) > largeBudget {
		largeInUse.Add(-int64(copyBytes))
		return
	}
	smallBuffers.Put(s.p)
	s.p = relayBuffers.Get().(*[]byte)
}
