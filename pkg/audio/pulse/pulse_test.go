package pulse

import (
	"encoding/binary"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/audio/mix"
	"github.com/ygelfand/libcountertop/pkg/audio/stereo"
)

type output struct {
	joined chan mix.Source
	left   chan mix.Source
	heard  time.Time
}

func (o *output) Join(src mix.Source)   { o.joined <- src }
func (o *output) Leave(src mix.Source)  { o.left <- src }
func (o *output) When(uint64) time.Time { return o.heard }

type peer struct {
	t    *testing.T
	conn net.Conn
	tag  uint32
}

func (p *peer) next() (channel uint32, r *reader) {
	p.t.Helper()
	var header [headerSize]byte
	if _, err := io.ReadFull(p.conn, header[:]); err != nil {
		p.t.Fatal(err)
	}
	body := make([]byte, binary.BigEndian.Uint32(header[:]))
	if _, err := io.ReadFull(p.conn, body); err != nil {
		p.t.Fatal(err)
	}
	return binary.BigEndian.Uint32(header[4:]), &reader{b: body}
}

func (p *peer) expect(op uint32) *reader {
	p.t.Helper()
	_, r := p.next()
	if got := r.u32(); got != op {
		p.t.Fatalf("got message %d, want %d", got, op)
	}
	r.u32()
	return r
}

func (p *peer) ask(op uint32, fill func(w *writer)) *reader {
	p.t.Helper()
	p.tag++
	w := message(op, p.tag)
	if fill != nil {
		fill(w)
	}
	p.put(w.packet())
	return p.expect(opReply)
}

func (p *peer) put(b []byte) {
	p.t.Helper()
	if _, err := p.conn.Write(b); err != nil {
		p.t.Fatal(err)
	}
}

func (p *peer) play(id uint32, v float32, frames int) {
	p.t.Helper()
	b := make([]byte, headerSize, headerSize+frames*8)
	for range 2 * frames {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	binary.BigEndian.PutUint32(b, uint32(frames*8))
	binary.BigEndian.PutUint32(b[4:], id)
	p.put(b)
}

func connect(t *testing.T, o *output) *peer {
	t.Helper()
	dir, err := os.MkdirTemp("", "pulse")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	s, err := Listen(Options{Path: path, Rate: 48000, Output: o})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Run(t.Context()) }()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	p := &peer{t: t, conn: conn}
	r := p.ask(opAuth, func(w *writer) { w.u32(35 | 1<<31) })
	if got := r.u32(); got != version {
		t.Fatalf("version %d, want %d", got, version)
	}
	p.ask(opSetClientName, (*writer).noProperties)
	return p
}

func (p *peer) open(channels byte) (id uint32, asked int) {
	p.t.Helper()
	r := p.ask(opCreatePlayback, func(w *writer) {
		w.spec(spec{format: formatFloat32, channels: channels, rate: 48000})
		w.channels(make([]byte, channels))
		w.u32(undefined)
		w.text("")
		w.u32(undefined)
		w.flag(true)
		w.u32(512 * 8 * 3)
		w.u32(undefined)
		w.u32(512 * 4)
	})
	id = r.u32()
	r.u32()
	asked = int(r.u32())
	return id, asked
}

func newOutput() *output {
	return &output{joined: make(chan mix.Source, 1), left: make(chan mix.Source, 1)}
}

func TestAStreamPlaysWhatItsClientWrites(t *testing.T) {
	o := newOutput()
	o.heard = time.Now().Add(time.Hour)
	p := connect(t, o)
	id, asked := p.open(2)
	if want := 4800 * 8; asked != want {
		t.Fatalf("asked for %d bytes, want %d", asked, want)
	}
	p.play(id, 0.5, asked/8)
	p.ask(opCork, func(w *writer) { w.u32(id); w.flag(false) })
	src := <-o.joined

	out := make([]int16, 2*1024)
	src.Render(0, out)
	if out[0] != 16383 || out[len(out)-1] != 16383 {
		t.Errorf("played %d … %d, want 16383", out[0], out[len(out)-1])
	}
	p.expect(opStarted)
	r := p.expect(opRequest)
	if ch, n := r.u32(), r.u32(); ch != id || n != 1024*8 {
		t.Errorf("asked stream %d for %d bytes, want %d for %d", ch, n, id, 1024*8)
	}

	r = p.ask(opGetLatency, func(w *writer) { w.u32(id); w.now() })
	r.tag('U')
	if got := binary.BigEndian.Uint64(r.take(8)); got < uint64(time.Minute.Microseconds()) {
		t.Errorf("latency %d µs, want nearly an hour", got)
	}

	p.ask(opCork, func(w *writer) { w.u32(id); w.flag(true) })
	if <-o.left != src {
		t.Error("a different source left")
	}
}

func TestADroppedClientLeavesTheOutput(t *testing.T) {
	o := newOutput()
	p := connect(t, o)
	id, _ := p.open(2)
	p.ask(opCork, func(w *writer) { w.u32(id); w.flag(false) })
	src := <-o.joined
	_ = p.conn.Close()
	select {
	case got := <-o.left:
		if got != src {
			t.Error("a different source left")
		}
	case <-time.After(5 * time.Second):
		t.Error("the stream never left")
	}
}

func requested(c *client) int {
	total := 0
	for b := c.out; len(b) > 0; {
		n := headerSize + int(binary.BigEndian.Uint32(b))
		r := &reader{b: b[headerSize:n]}
		op := r.u32()
		r.u32()
		r.u32()
		if op == opRequest {
			total += int(r.u32())
		}
		b = b[n:]
	}
	c.out = c.out[:0]
	return total
}

func TestAStreamOutlastsPausesWhenItsClientWritesWholeBlocks(t *testing.T) {
	const block, period = 8192, 1024
	c := &client{s: &Server{o: Options{Rate: 48000, Output: newOutput()}}}
	c.more.L = &c.mu
	s := &stream{
		c:      c,
		spec:   spec{format: formatFloat32, channels: 2, rate: 48000},
		layout: stereo.Wave(2),
	}
	s.size(3*block, block/2)
	credit := s.want()
	out := make([]int16, 2*period)
	silent := 0
	for i := range 5000 {
		credit += requested(c)
		for ; credit > 0; credit -= block {
			s.write(make([]byte, block))
		}
		if i%50 == 49 {
			s.flush()
		}
		s.Render(uint64(i*period), out)
		silent++
		if s.playing {
			silent = 0
		}
		if silent > 10 {
			t.Fatalf("stalled after %d periods with %d bytes queued", i, len(s.queue))
		}
	}
}

func TestAFlushedStreamAsksAgain(t *testing.T) {
	p := connect(t, newOutput())
	id, asked := p.open(2)
	p.play(id, 0.5, asked/8)
	w := message(opFlush, 99)
	w.u32(id)
	p.put(w.packet())
	r := p.expect(opRequest)
	if ch, n := r.u32(), r.u32(); ch != id || int(n) != asked {
		t.Errorf("asked stream %d for %d bytes, want %d for %d", ch, n, id, asked)
	}
	p.expect(opReply)
}
