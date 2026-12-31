// Package pulse takes sound from programs that play to a PulseAudio server.
package pulse

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ygelfand/libcountertop/pkg/audio/mix"
	"github.com/ygelfand/libcountertop/pkg/audio/stereo"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
)

const sink = "speaker"

// Output takes interleaved stereo sources.
type Output interface {
	Join(src mix.Source)
	Leave(src mix.Source)
	When(frame uint64) time.Time
}

type Options struct {
	Path   string
	Rate   int
	Output Output
}

type Server struct {
	o Options
	l net.Listener

	heard atomic.Int64
}

// Heard is when a stream last played anything but silence.
func (s *Server) Heard() time.Time { return time.Unix(0, s.heard.Load()) }

func Listen(o Options) (*Server, error) {
	if err := os.Remove(o.Path); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("pulse: %w", err)
	}
	l, err := net.Listen("unix", o.Path)
	if err != nil {
		return nil, fmt.Errorf("pulse: %w", err)
	}
	return &Server{o: o, l: l}, nil
}

func (s *Server) Run(ctx context.Context) error {
	defer context.AfterFunc(ctx, func() { _ = s.l.Close() })()
	for {
		conn, err := s.l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("pulse: %w", err)
		}
		c := &client{s: s, conn: conn, streams: map[uint32]*stream{}}
		c.more.L = &c.mu
		safe.Go("pulse client", func() {
			defer context.AfterFunc(ctx, c.close)()
			c.serve()
		})
		safe.Go("pulse replies", c.write)
	}
}

type client struct {
	s       *Server
	conn    net.Conn
	streams map[uint32]*stream
	count   uint32

	mu     sync.Mutex
	more   sync.Cond
	out    []byte
	closed bool
}

func (c *client) close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.more.Signal()
	_ = c.conn.Close()
}

func (c *client) send(w *writer) {
	c.mu.Lock()
	c.out = append(c.out, w.packet()...)
	c.mu.Unlock()
	c.more.Signal()
}

func (c *client) write() {
	var sending []byte
	for {
		c.mu.Lock()
		for len(c.out) == 0 && !c.closed {
			c.more.Wait()
		}
		if c.closed {
			c.mu.Unlock()
			return
		}
		sending, c.out = c.out, sending[:0]
		c.mu.Unlock()
		if _, err := c.conn.Write(sending); err != nil {
			c.close()
			return
		}
	}
}

func (c *client) serve() {
	defer func() {
		c.close()
		for _, s := range c.streams {
			s.cork(true)
		}
	}()
	if err := c.read(); err != nil && !hungUp(err) {
		slog.Warn("a pulse client was dropped", "err", err)
	}
}

func hungUp(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET)
}

func (c *client) read() error {
	var header [headerSize]byte
	var body []byte
	for {
		if _, err := io.ReadFull(c.conn, header[:]); err != nil {
			return err
		}
		n, channel := binary.BigEndian.Uint32(header[:]), binary.BigEndian.Uint32(header[4:])
		if n > maxFrame {
			return fmt.Errorf("pulse: a frame of %d bytes", n)
		}
		if cap(body) < int(n) {
			body = make([]byte, n)
		}
		body = body[:n]
		if _, err := io.ReadFull(c.conn, body); err != nil {
			return err
		}
		if channel != commands {
			if s := c.streams[channel]; s != nil {
				s.write(body)
			}
			continue
		}
		r := &reader{b: body}
		op, tag := r.u32(), r.u32()
		if r.err != nil {
			return r.err
		}
		if err := c.handle(op, tag, r); err != nil {
			return err
		}
	}
}

func (c *client) fail(tag, code uint32) {
	w := message(opError, tag)
	w.u32(code)
	c.send(w)
}

func (c *client) handle(op, tag uint32, r *reader) error {
	reply := message(opReply, tag)
	switch op {
	case opAuth:
		if v := r.u32() & versionMask; v < version {
			return fmt.Errorf("pulse: protocol version %d", v)
		}
		reply.u32(version)
	case opSetClientName:
		reply.u32(0)
	case opSubscribe, opGetSourceList:
	case opGetServerInfo:
		reply.text("pulseaudio")
		reply.text("13.0")
		reply.text("root")
		reply.text("localhost")
		reply.spec(c.s.spec())
		reply.text(sink)
		reply.text("")
		reply.u32(0)
	case opGetSinkInfo:
		index, name := r.u32(), r.text()
		if index != 0 && name != sink && name != "@DEFAULT_SINK@" {
			c.fail(tag, errNoEntity)
			return r.err
		}
		c.s.describe(reply)
	case opGetSinkInfoList:
		c.s.describe(reply)
	case opGetSourceInfo:
		c.fail(tag, errNoEntity)
		return nil
	case opCreatePlayback:
		return c.create(tag, r)
	case opDeletePlayback, opCork, opFlush, opGetLatency:
		s := c.streams[r.u32()]
		if s == nil {
			c.fail(tag, errNoEntity)
			return r.err
		}
		switch op {
		case opDeletePlayback:
			s.cork(true)
			delete(c.streams, s.id)
		case opCork:
			s.cork(r.flag())
		case opFlush:
			s.flush()
		case opGetLatency:
			reply = s.latency(r.time(), tag)
		}
	default:
		slog.Debug("a pulse command is not supported", "command", op)
		c.fail(tag, errNotSupported)
		return nil
	}
	if r.err == nil {
		c.send(reply)
	}
	return r.err
}

func (c *client) create(tag uint32, r *reader) error {
	format, channels := r.spec(), r.channels()
	r.u32()
	r.text()
	r.u32()
	corked := r.flag()
	target := r.u32()
	r.u32()
	least := r.u32()
	if r.err != nil {
		return r.err
	}
	layout := stereo.Wave(int(format.channels))
	if format.frame() == 0 || format.rate != uint32(c.s.o.Rate) ||
		len(layout) != int(format.channels) {
		slog.Warn(
			"a pulse stream was refused",
			"format", format.format, "channels", format.channels, "rate", format.rate,
		)
		c.fail(tag, errInvalid)
		return nil
	}
	s := &stream{c: c, id: c.count, spec: format, layout: layout, corked: true}
	c.count++
	s.size(target, least)
	c.streams[s.id] = s
	slog.Debug(
		"a pulse stream opened",
		"channels", format.channels, "rate", format.rate, "target", s.target, "least", s.least,
	)

	w := message(opReply, tag)
	w.u32(s.id)
	w.u32(s.id)
	w.u32(uint32(s.want()))
	w.u32(uint32(2 * s.target))
	w.u32(uint32(s.target))
	w.u32(uint32(s.start()))
	w.u32(uint32(s.least))
	w.spec(format)
	w.channels(channels)
	w.u32(0)
	w.text(sink)
	w.flag(false)
	w.usec(0)
	c.send(w)
	if !corked {
		s.cork(false)
	}
	return nil
}

func (s *Server) spec() spec {
	return spec{format: formatInt16, channels: 2, rate: uint32(s.o.Rate)}
}

func (s *Server) describe(w *writer) {
	w.u32(0)
	w.text(sink)
	w.text("Speaker")
	w.spec(s.spec())
	w.channels([]byte{1, 2})
	w.u32(undefined)
	w.volumes(2)
	w.flag(false)
	w.u32(undefined)
	w.text("")
	w.usec(0)
	w.text("countertop")
	w.u32(0)
	w.noProperties()
	w.usec(0)
}
