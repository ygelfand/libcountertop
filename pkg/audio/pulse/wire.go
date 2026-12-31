package pulse

import (
	"bytes"
	"encoding/binary"
	"errors"
	"time"
)

const (
	version     = 13
	versionMask = 0xffff
	commands    = 0xffffffff
	undefined   = 0xffffffff
	headerSize  = 20
	maxFrame    = 16 << 20
	normVolume  = 0x10000
)

const (
	opError           = 0
	opReply           = 2
	opCreatePlayback  = 3
	opDeletePlayback  = 4
	opAuth            = 8
	opSetClientName   = 9
	opGetLatency      = 14
	opGetServerInfo   = 20
	opGetSinkInfo     = 21
	opGetSinkInfoList = 22
	opGetSourceInfo   = 23
	opGetSourceList   = 24
	opSubscribe       = 35
	opCork            = 41
	opFlush           = 42
	opRequest         = 61
	opStarted         = 86
)

const (
	errInvalid      = 3
	errNoEntity     = 5
	errNotSupported = 19
)

const (
	formatInt16   = 3
	formatFloat32 = 5
)

var errMessage = errors.New("pulse: malformed message")

type spec struct {
	format   byte
	channels byte
	rate     uint32
}

func (s spec) frame() int {
	switch s.format {
	case formatInt16:
		return 2 * int(s.channels)
	case formatFloat32:
		return 4 * int(s.channels)
	}
	return 0
}

type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if r.err != nil || n < 0 || len(r.b) < n {
		r.err = errMessage
		return make([]byte, max(0, min(n, 8)))
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) tag(want byte) {
	if r.take(1)[0] != want {
		r.err = errMessage
	}
}

func (r *reader) u32() uint32 {
	r.tag('L')
	return binary.BigEndian.Uint32(r.take(4))
}

func (r *reader) flag() bool {
	switch r.take(1)[0] {
	case '1':
		return true
	case '0':
	default:
		r.err = errMessage
	}
	return false
}

func (r *reader) text() string {
	switch r.take(1)[0] {
	case 'N':
		return ""
	case 't':
		if end := bytes.IndexByte(r.b, 0); end >= 0 {
			return string(r.take(end + 1)[:end])
		}
	}
	r.err = errMessage
	return ""
}

func (r *reader) spec() spec {
	r.tag('a')
	b := r.take(6)
	return spec{format: b[0], channels: b[1], rate: binary.BigEndian.Uint32(b[2:])}
}

func (r *reader) channels() []byte {
	r.tag('m')
	n := int(r.take(1)[0])
	if r.err != nil {
		return nil
	}
	return bytes.Clone(r.take(n))
}

func (r *reader) time() [8]byte {
	r.tag('T')
	return [8]byte(r.take(8))
}

type writer struct{ b []byte }

func message(op, tag uint32) *writer {
	w := &writer{b: make([]byte, headerSize, 256)}
	binary.BigEndian.PutUint32(w.b[4:], commands)
	w.u32(op)
	w.u32(tag)
	return w
}

func (w *writer) packet() []byte {
	binary.BigEndian.PutUint32(w.b, uint32(len(w.b)-headerSize))
	return w.b
}

func (w *writer) u32(v uint32) { w.b = binary.BigEndian.AppendUint32(append(w.b, 'L'), v) }
func (w *writer) u64(v uint64) { w.b = binary.BigEndian.AppendUint64(append(w.b, 'R'), v) }

func (w *writer) s64(v int64) {
	w.b = binary.BigEndian.AppendUint64(append(w.b, 'r'), uint64(v))
}

func (w *writer) usec(d time.Duration) {
	w.b = binary.BigEndian.AppendUint64(append(w.b, 'U'), uint64(max(0, d.Microseconds())))
}

func (w *writer) flag(on bool) {
	if on {
		w.b = append(w.b, '1')
		return
	}
	w.b = append(w.b, '0')
}

func (w *writer) text(s string) {
	if s == "" {
		w.b = append(w.b, 'N')
		return
	}
	w.b = append(append(append(w.b, 't'), s...), 0)
}

func (w *writer) spec(s spec) {
	w.b = binary.BigEndian.AppendUint32(append(w.b, 'a', s.format, s.channels), s.rate)
}

func (w *writer) channels(m []byte) {
	w.b = append(append(w.b, 'm', byte(len(m))), m...)
}

func (w *writer) volumes(channels int) {
	w.b = append(w.b, 'v', byte(channels))
	for range channels {
		w.b = binary.BigEndian.AppendUint32(w.b, normVolume)
	}
}

func (w *writer) noProperties() { w.b = append(w.b, 'P', 'N') }

func (w *writer) time(t [8]byte) { w.b = append(append(w.b, 'T'), t[:]...) }

func (w *writer) now() {
	t := time.Now()
	w.b = binary.BigEndian.AppendUint32(append(w.b, 'T'), uint32(t.Unix()))
	w.b = binary.BigEndian.AppendUint32(w.b, uint32(t.Nanosecond()/1000))
}
