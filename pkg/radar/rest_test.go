package radar

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type weather schema.RadarSource

func (w weather) Read() schema.Weather {
	return schema.Weather{RadarSource: schema.RadarSource(w)}
}

func (weather) Update(func(*schema.Weather)) error { return nil }

type maps struct{ tile []byte }

func (m maps) RoundTrip(req *http.Request) (*http.Response, error) {
	now := time.Now().UTC()
	body := m.tile
	switch req.URL.String() {
	case hrrrIndex:
		body = fmt.Appendf(
			nil,
			`{"model_init_utc":%q}`,
			now.Truncate(time.Hour).Format(time.RFC3339),
		)
	case rainIndex:
		var past []string
		for i := frames - 1; i >= 0; i-- {
			at := now.Add(-time.Duration(i) * frameStep).Unix()
			past = append(past, fmt.Sprintf(`{"time":%d,"path":"/%d"}`, at, at))
		}
		body = fmt.Appendf(
			nil,
			`{"host":"https://tiles","radar":{"past":[%s]}}`,
			strings.Join(past, ","),
		)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewReader(body)),
		Request:    req,
	}, nil
}

func TestEverySourceRestsOnItsCurrentFrame(t *testing.T) {
	var tile bytes.Buffer
	if err := png.Encode(&tile, image.NewNRGBA(image.Rect(0, 0, 256, 256))); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		source   schema.RadarSource
		forecast bool
	}{
		{schema.RadarAuto, true},
		{schema.RadarNWS, true},
		{schema.RadarRainViewer, false},
	} {
		t.Run(string(c.source), func(t *testing.T) {
			r := New(Options{
				Client:   &http.Client{Transport: maps{tile.Bytes()}},
				Settings: weather(c.source),
				CacheDir: t.TempDir(),
				Home:     func(context.Context) (float64, float64, error) { return 40, -90, nil },
			})
			req := Request{Size: image.Pt(80, 128), Miles: 100}
			m, err := r.compose(t.Context(), req, func(Map) {})
			if err != nil {
				t.Fatal(err)
			}
			if got := len(m.Frames) > frames; len(m.Frames) < frames || got != c.forecast {
				t.Fatalf("loaded %d frames", len(m.Frames))
			}
			r.have = m

			r.Rest()

			kept, _, ok := r.Get(req)
			if !ok || len(kept.Frames) != 1 || !kept.Frames[0].At.Equal(m.Now) {
				t.Errorf("rested on %d frames, complete %v", len(kept.Frames), ok)
			}
		})
	}
}

func TestARestingRadarKeepsOnlyTheCurrentFrame(t *testing.T) {
	now := time.Now()
	req := Request{Size: image.Pt(4, 4), Miles: 100}
	loaded := []Frame{
		{At: now.Add(-10 * time.Minute)},
		{At: now},
		{At: now.Add(15 * time.Minute)},
	}
	r := New(Options{})
	r.have = Map{Frames: loaded, Now: now, Built: now, asked: req}

	r.Rest()

	m, _, ok := r.Get(req)
	if !ok || len(m.Frames) != 1 || !m.Frames[0].At.Equal(now) {
		t.Fatalf("a resting radar shows %d frames, complete %v", len(m.Frames), ok)
	}
	if cap(m.Frames) != 1 {
		t.Error("the other frames are still held")
	}
}

func TestRestLeavesALoadingRadarAlone(t *testing.T) {
	r := New(Options{})
	r.Rest()
	r.have.Frames = make([]Frame, 2)
	r.building = true
	r.Rest()
	if n := len(r.have.Frames); n != 2 {
		t.Errorf("%d frames left of a map still loading, want 2", n)
	}
}
