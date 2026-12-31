package webm

import (
	"bytes"
	"compress/zlib"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/at-wat/ebml-go"
)

const (
	packedZlib   = 0
	packedHeader = 3
	textMost     = 1 << 20
)

type contentEncoding struct {
	ContentEncodingType uint64
	ContentCompression  struct {
		ContentCompAlgo     uint64
		ContentCompSettings []byte
	}
}

type subtitleTrack struct {
	number uint64
	codec  string
	packed []contentEncoding
}

func (s subtitleTrack) unpack(data []byte) ([]byte, error) {
	for _, e := range slices.Backward(s.packed) {
		if e.ContentEncodingType != 0 {
			continue
		}
		switch e.ContentCompression.ContentCompAlgo {
		case packedZlib:
			z, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, err
			}
			if data, err = io.ReadAll(io.LimitReader(z, textMost)); err != nil {
				return nil, err
			}
		case packedHeader:
			data = slices.Concat(e.ContentCompression.ContentCompSettings, data)
		}
	}
	return data, nil
}

// said hands over a subtitle track's block, and is false for any other track.
func (r *Reader) said(b ebml.Block, long uint64) bool {
	i := slices.IndexFunc(
		r.subs,
		func(s subtitleTrack) bool { return s.number == b.TrackNumber },
	)
	if i < 0 {
		return false
	}
	s := r.subs[i]
	if r.Texts == nil || !strings.HasPrefix(s.codec, "S_TEXT/") {
		return true
	}
	at := time.Duration((r.cluster + int64(b.Timecode)) * r.scale)
	for _, data := range b.Data {
		text, err := s.unpack(data)
		if err != nil {
			slog.Debug("a matroska subtitle would not unpack", "track", i, "err", err)
			continue
		}
		r.Texts(Text{
			Index: i, Codec: s.codec, At: at,
			Long: time.Duration(int64(long) * r.scale), Data: text,
		})
	}
	return true
}
