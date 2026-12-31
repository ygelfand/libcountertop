package forecastview

import (
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/display/gpu"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
)

const (
	frameEvery = time.Second / 60

	unitScene = 0
	unitGrain = 1
	unitHeat  = 2
	unitStill = 3

	// easing is the share of the way to the picked hour the picture moves in a frame.
	easing = 0.3
)

// stage draws the moving page behind the text, for as long as the page is on the screen.
type stage struct {
	gpu         *gpu.Renderer
	orientation func() geometry.Orientation
	showing     func() bool
	fps         func() int

	mu      sync.Mutex
	layer   *gpu.Layer
	area    ui.Rect
	rot     geometry.Orientation
	want    *scene
	drawn   *scene
	picked  float64
	at      float64
	tile    int
	broken  bool
	running bool
	began   time.Time
}

type showing int

const (
	unavailable showing = iota
	preparing
	drawn
)

// keep shows a scene, and reports how far it has got.
func (s *stage) keep(area ui.Rect, want *scene, picked float64, tile int) showing {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broken {
		return unavailable
	}
	if s.layer != nil && (s.area.W != area.W || s.area.H != area.H || !s.layer.Alive()) {
		s.close()
	}
	if s.layer == nil {
		l, err := s.gpu.Open(area.W, area.H)
		if err != nil {
			s.fail("opening the GPU layer", err)
			return unavailable
		}
		s.layer, s.area, s.drawn = l, ui.Rect{}, nil
	}
	if rot := s.orientation(); s.area != area || s.rot != rot {
		if err := s.layer.Place(area); err != nil {
			s.fail("placing the GPU layer", err)
			s.close()
			return unavailable
		}
		s.area, s.rot = area, rot
	}
	s.want, s.picked, s.tile = want, picked, tile
	if !s.running {
		s.running, s.began, s.at = true, time.Now(), picked
		safe.Go("forecast page", s.run)
	}
	if s.drawn == nil {
		return preparing
	}
	return drawn
}

func (s *stage) fail(doing string, err error) {
	if errors.Is(err, gpu.ErrNoHelper) || s.layer != nil && !s.layer.Alive() {
		return
	}
	slog.Error("the forecast page stopped "+doing, "err", err)
	s.broken = true
}

func (s *stage) close() {
	if s.layer != nil {
		_ = s.layer.Close()
		s.layer = nil
	}
}

func (s *stage) run() {
	t := time.NewTicker(frameEvery)
	defer t.Stop()
	var last time.Time
	for now := range t.C {
		if !s.showing() {
			break
		}
		if fps := s.fps(); fps > 0 &&
			now.Sub(last) < time.Second/time.Duration(fps)-2*time.Millisecond {
			continue
		}
		last = now
		if !s.frame(now) {
			break
		}
	}
	s.mu.Lock()
	s.close()
	s.running, s.drawn = false, nil
	s.mu.Unlock()
}

func (s *stage) frame(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.layer == nil {
		return false
	}
	if want, layer, first := s.want, s.layer, s.drawn == nil; want != s.drawn {
		s.mu.Unlock()
		err := s.prepare(layer, want, first)
		s.mu.Lock()
		if s.layer != layer {
			return s.layer != nil
		}
		if err != nil {
			s.fail("drawing the forecast", err)
			return false
		}
		s.drawn = want
	}
	s.at += (s.picked - s.at) * easing
	if err := s.layer.Values(s.drawn.values(now.Sub(s.began), s.at, s.tile), 0, 0, 0); err != nil {
		s.fail("drawing a frame", err)
		return false
	}
	return true
}

// prepare draws the still part of a scene once and hands it to the layer as a picture.
func (s *stage) prepare(layer *gpu.Layer, want *scene, first bool) error {
	began := time.Now()
	still, err := s.gpu.OpenOffscreen(layer.W, layer.H)
	if err != nil {
		return err
	}
	defer still.Close()
	painted, noise := want.paint(), grain()
	if err := errors.Join(
		still.Texture(unitScene, painted),
		still.Texture(unitGrain, noise),
		still.Texture(unitHeat, want.warmths()),
		still.Values(want.values(0, 0, -1), 0, 0, 0),
	); err != nil {
		return err
	}
	if err := still.Program(stillShader(), 0); err != nil {
		return err
	}
	picture, err := still.Read()
	if err != nil {
		return err
	}
	if err := errors.Join(
		layer.Texture(unitScene, painted),
		layer.Texture(unitStill, picture),
	); err != nil {
		return err
	}
	if first {
		if err := errors.Join(
			layer.Texture(unitGrain, noise),
			layer.Values(want.values(0, 0, -1), 0, 0, 0),
		); err != nil {
			return err
		}
		if err := layer.Program(liveShader(), 0); err != nil {
			return err
		}
	}
	slog.Debug("the forecast page is drawn", "took", time.Since(began).Round(time.Millisecond))
	return nil
}
