package webm

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"testing"
	"time"
)

const (
	idBlockDuration = 0x9B
	idEncodings     = 0x6D80
	idEncoding      = 0x6240
	idCompression   = 0x5034
	idCompAlgo      = 0x4254
	idCompSettings  = 0x4255
)

func TestTextSubtitlesAreHandedOverUnpackedAndNeverAsSound(t *testing.T) {
	var small bytes.Buffer
	z := zlib.NewWriter(&small)
	_, _ = z.Write([]byte("packed"))
	_ = z.Close()
	track := func(n uint64, codec string, more ...[]byte) []byte {
		return el(idTrackEntry, cat(
			el(idTrackNumber, u(n)), el(idCodecID, []byte(codec)), cat(more...),
		))
	}
	packed := func(algo uint64, settings []byte) []byte {
		return el(idEncodings, el(idEncoding, el(idCompression, cat(
			el(idCompAlgo, u(algo)), el(idCompSettings, settings),
		))))
	}
	tracks := el(idTracks, cat(
		track(3, "S_HDMV/PGS"),
		track(4, "S_TEXT/UTF8", packed(packedZlib, nil)),
		track(1, "A_AAC"),
		track(2, "V_MPEG4/ISO/AVC"),
		track(5, "S_TEXT/ASS", packed(packedHeader, []byte("0,"))),
	))
	group := func(n byte, rel int16, data string, long uint64) []byte {
		return el(idBlockGroup, cat(el(idBlock, block(n, rel, data)), el(idBlockDuration, u(long))))
	}
	s := cat(
		el(idEBML, el(0x4282, []byte("matroska"))),
		el(idSegment, cat(tracks, el(idCluster, cat(
			el(idTimecode, u(1000)),
			group(3, 0, "picture", 500),
			group(4, 10, small.String(), 2000),
			el(idSimpleBlock, block(1, 20, "sound")),
			group(5, 30, "rest", 1500),
		)))),
	)

	var said []Text
	r := NewReader(bytes.NewReader(s))
	r.Texts = func(x Text) { said = append(said, x) }
	f, err := r.Next()
	if err != nil || string(f.Data) != "sound" {
		t.Fatalf("first sound frame %+v, %v", f, err)
	}
	if v, ok := r.Paired(); !ok || v.Codec != "V_MPEG4/ISO/AVC" {
		t.Errorf("the picture track is %+v", v)
	}
	if _, err := r.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("after the last frame: %v", err)
	}
	want := []Text{
		{1, "S_TEXT/UTF8", 1010 * time.Millisecond, 2 * time.Second, []byte("packed")},
		{2, "S_TEXT/ASS", 1030 * time.Millisecond, 1500 * time.Millisecond, []byte("0,rest")},
	}
	if len(said) != len(want) {
		t.Fatalf("lines %+v", said)
	}
	for i, w := range want {
		g := said[i]
		if g.Index != w.Index || g.Codec != w.Codec || g.At != w.At || g.Long != w.Long ||
			string(g.Data) != string(w.Data) {
			t.Errorf("line %d is %+v %q, want %+v %q", i, g, g.Data, w, w.Data)
		}
	}
}
