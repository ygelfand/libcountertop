package pulse

import (
	"encoding/binary"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/ygelfand/libcountertop/pkg/audio/stereo"
)

const (
	leastTarget = 100 * time.Millisecond
	mostTarget  = 2 * time.Second
)

type stream struct {
	c      *client
	id     uint32
	spec   spec
	layout stereo.Layout

	target, least int

	mu    sync.Mutex
	queue []byte
	// Clients count bytes written beyond a request against the next one.
	asked         int
	corked        bool
	playing       bool
	written, read int64
	end           uint64
	samples       []float32
}

func (s *stream) size(target, least uint32) {
	frame := s.spec.frame()
	bytes := func(d time.Duration) int {
		return int(d*time.Duration(s.spec.rate)/time.Second) * frame
	}
	low, high := bytes(leastTarget), bytes(mostTarget)
	s.target = low
	if target != undefined {
		s.target = int(min(max(target, uint32(low)), uint32(high)))
	}
	s.target -= s.target % frame
	s.least = s.target / 4
	if least != undefined && least > 0 {
		s.least = int(min(least, uint32(s.target/4)))
	}
	s.least = max(frame, s.least-s.least%frame)
}

func (s *stream) start() int { return s.target - s.least }

// want reports the bytes to ask the client for now, zero while enough is on its way.
func (s *stream) want() int {
	n := s.target - len(s.queue) - s.asked
	if n < s.least {
		return 0
	}
	s.asked += n
	return n
}

func (s *stream) write(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked -= len(b)
	s.written += int64(len(b))
	s.queue = append(s.queue, b...)
}

func (s *stream) flush() {
	s.mu.Lock()
	s.queue = s.queue[:0]
	s.written = s.read
	s.playing = false
	n := s.want()
	s.mu.Unlock()
	s.request(n)
}

func (s *stream) cork(on bool) {
	s.mu.Lock()
	was := s.corked
	s.corked = on
	if on {
		s.playing = false
	}
	s.mu.Unlock()
	switch {
	case was && !on:
		s.c.s.o.Output.Join(s)
	case !was && on:
		s.c.s.o.Output.Leave(s)
	}
}

func (s *stream) request(n int) {
	if n == 0 {
		return
	}
	w := message(opRequest, undefined)
	w.u32(s.id)
	w.u32(uint32(n))
	s.c.send(w)
}

func (s *stream) Render(at uint64, out []int16) {
	s.mu.Lock()
	if s.corked {
		s.mu.Unlock()
		return
	}
	began := !s.playing && len(s.queue) >= s.start()
	if began {
		s.playing = true
	}
	if s.playing {
		frame, frames := s.spec.frame(), len(out)/2
		n := min(len(s.queue)/frame, frames)
		s.convert(s.queue[:n*frame], out)
		s.queue = append(s.queue[:0], s.queue[n*frame:]...)
		s.read += int64(n * frame)
		s.end = at + uint64(n)
		s.playing = n == frames
	}
	n := s.want()
	s.mu.Unlock()
	if began {
		w := message(opStarted, undefined)
		w.u32(s.id)
		s.c.send(w)
	}
	s.request(n)
}

func (s *stream) convert(in []byte, out []int16) {
	s.samples = s.samples[:0]
	switch s.spec.format {
	case formatFloat32:
		for ; len(in) >= 4; in = in[4:] {
			s.samples = append(s.samples, math.Float32frombits(binary.LittleEndian.Uint32(in)))
		}
	case formatInt16:
		for ; len(in) >= 2; in = in[2:] {
			v := int16(binary.LittleEndian.Uint16(in))
			s.samples = append(s.samples, float32(v)/math.MaxInt16)
		}
	}
	if slices.ContainsFunc(s.samples, func(v float32) bool { return v != 0 }) {
		s.c.s.heard.Store(time.Now().UnixNano())
	}
	copy(out, stereo.Fold(s.samples, s.layout))
}

func (s *stream) latency(asked [8]byte, tag uint32) *writer {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ahead time.Duration
	if s.playing {
		ahead = time.Until(s.c.s.o.Output.When(s.end))
	}
	w := message(opReply, tag)
	w.usec(ahead)
	w.usec(0)
	w.flag(s.playing)
	w.time(asked)
	w.now()
	w.s64(s.written)
	w.s64(s.read)
	w.u64(0)
	w.u64(uint64(s.read))
	return w
}
