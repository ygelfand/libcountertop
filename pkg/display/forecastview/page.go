// Package forecastview is the Weather app: the coming hours as one moving picture.
package forecastview

import (
	"context"
	"log/slog"
	"sync"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/astro"
	"github.com/ygelfand/libcountertop/pkg/display/apps"
	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/display/gpu"
	"github.com/ygelfand/libcountertop/pkg/display/navigation"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/weather"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
	"github.com/ygelfand/libcountertop/pkg/say"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"github.com/ygelfand/libcountertop/pkg/settings/storage"
)

const (
	refresh  = 5 * time.Minute
	homeWait = 10 * time.Second
)

type View struct{}

func (*View) Covers() bool { return true }

func (*View) Wakes() bool { return true }

func (*View) Timeout() time.Duration { return shell.AppTimeout }

type Weather interface {
	Now() (weather.Reading, bool)
	Hourly() []weather.Hour
	Daily() []weather.Day
	Units() weather.Units
}

type Options struct {
	UI          *widgets.UI
	Shell       *shell.Shell
	GPU         *gpu.Renderer
	Orientation func() geometry.Orientation
	Weather     Weather
	Home        func(context.Context) (lat, lon float64, err error)
	Visual      storage.Section[schema.Visual]
	Clock24     func() bool
	Again       func(w *gogui.Window, after time.Duration)
	Gate        func(*gogui.Window) gogui.View
	Settings    func() shell.View
}

type Page struct {
	o     Options
	view  *View
	stage *stage

	mu       sync.Mutex
	picked   float64
	tile     int
	held     widgets.Drag
	base     forecast
	scene    *scene
	made     sceneKey
	lat, lon float64
	located  bool
	locating bool
}

// sceneKey is everything a drawn scene depends on.
type sceneKey struct {
	w, h, tile int
	at         time.Time
	first      time.Time
	hours      int
	days       int
	units      weather.Units
	located    bool
	sum, sure  float64
}

func New(o Options) *Page {
	p := &Page{o: o, view: &View{}, tile: -1}
	p.stage = &stage{
		gpu:         o.GPU,
		orientation: o.Orientation,
		showing:     func() bool { return o.Shell.Visible(p.view) },
		fps:         func() int { return o.Visual.Read().MaxFPS },
	}
	return p
}

func (p *Page) App() apps.App {
	return apps.App{
		ID:   schema.AppForecast,
		Name: func() string { return say.T("weather.app") },
		Icon: "mdi:weather-partly-cloudy",
		Open: p.Open,
	}
}

func (p *Page) Open() {
	p.mu.Lock()
	p.picked, p.tile = 0, -1
	p.mu.Unlock()
	p.o.Shell.Push(p.view)
}

func (p *Page) Screen(v shell.View) *navigation.Screen {
	if v != p.view {
		return nil
	}
	return &navigation.Screen{View: v, Clear: true, Fixed: true, Build: p.build}
}

func (p *Page) close() gogui.View {
	return widgets.LeaveCorner(
		p.o.UI.Presses.Pressable, "weather-close", widgets.CornerFloating, 1,
		func() { p.o.Shell.Remove(p.view) },
	)
}

func (p *Page) settings(vw int) gogui.View {
	return widgets.SettingsCorner(
		p.o.UI.Presses.Pressable, "weather-settings", vw, widgets.CornerFloating, 1,
		func() { p.o.Shell.OpenSettings(p.o.Settings()) },
	)
}

func (p *Page) build(w *gogui.Window) gogui.View {
	vw, vh := w.WindowSize()
	box := ui.Rect{W: vw, H: vh}
	frame := func(back gogui.Color, content ...gogui.View) gogui.View {
		return gogui.Column(gogui.ContainerCfg{
			ID: "weather", Sizing: gogui.FillFill, Padding: gogui.NoPadding, Color: back,
			Content: append(content, p.settings(vw), p.close()),
		})
	}
	dark := gogui.RGB(0x09, 0x0d, 0x1b)
	if p.o.Gate != nil {
		if gate := p.o.Gate(w); gate != nil {
			return frame(gogui.CurrentTheme().Cfg.ColorBackground, widgets.Placed(box, gate))
		}
	}
	p.locate()
	s := p.current(vw, vh)
	if s == nil {
		return frame(dark, widgets.Placed(box, p.waiting(w, vw, vh)))
	}
	p.mu.Lock()
	picked, tile := p.picked, p.tile
	p.mu.Unlock()
	back := gogui.ColorTransparent
	switch p.stage.keep(box, s, picked, s.marked(tile)) {
	case unavailable:
		back = dark
	case preparing:
		p.o.Again(w, widgets.SpinStep)
		return frame(dark, widgets.Placed(box, widgets.Spinner(vw, vh)))
	}
	p.o.Again(w, time.Minute)
	return frame(back,
		widgets.Placed(box, p.words(s, picked, tile, vw, vh)),
		widgets.Placed(box, p.touch(s)),
	)
}

func (p *Page) waiting(w *gogui.Window, vw, vh int) gogui.View {
	if _, ok := p.o.Weather.Now(); ok {
		p.o.Again(w, widgets.SpinStep)
		return widgets.Spinner(vw, vh)
	}
	p.o.Again(w, time.Second)
	return gogui.Column(gogui.ContainerCfg{
		Sizing: gogui.FillFill, HAlign: gogui.HAlignCenter, VAlign: gogui.VAlignMiddle,
		Content: []gogui.View{gogui.Label(say.T("weather.none"), widgets.Secondary())},
	})
}

func (p *Page) locate() {
	p.mu.Lock()
	due := !p.located && !p.locating && p.o.Home != nil
	p.locating = p.locating || due
	p.mu.Unlock()
	if !due {
		return
	}
	safe.Go("forecast home", func() {
		ctx, cancel := context.WithTimeout(context.Background(), homeWait)
		defer cancel()
		lat, lon, err := p.o.Home(ctx)
		p.mu.Lock()
		p.lat, p.lon, p.located, p.locating = lat, lon, err == nil, false
		p.mu.Unlock()
		if err != nil {
			slog.Info("the forecast page has no home location", "err", err)
			return
		}
		p.o.Shell.Redraw()
	})
}

// current is the scene to show, made again only when something in it changed.
func (p *Page) current(vw, vh int) *scene {
	hours, days := p.o.Weather.Hourly(), p.o.Weather.Daily()
	units := p.o.Weather.Units()
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	f := forecast{
		now:     now.Truncate(refresh),
		hours:   hours,
		days:    days,
		units:   units,
		lat:     p.lat,
		lon:     p.lon,
		located: p.located,
	}
	p.base = f
	tiles, span := len(days), float32(0)
	switch {
	case len(hours) >= 2:
		if day, ok := f.on(p.tile); ok {
			f, span = day, landscapeHours
		}
	case len(days) >= 2:
		f.hours, f.daily, tiles = fromDays(now, days), true, 0
		if len(f.hours) < 2 {
			return nil
		}
		f.now = f.hours[0].At
		span = float32(f.hours[len(f.hours)-1].At.Sub(f.now).Hours())
	default:
		return nil
	}
	key := sceneKey{
		sure: f.sure,
		w:    vw, h: vh, tile: p.tile, at: f.now, first: f.hours[0].At, hours: len(f.hours),
		days: len(days), units: f.units, located: f.located,
	}
	for i, h := range f.hours {
		key.sum += float64(
			i+1,
		) * (known(h.Temperature) + known(h.Rain) + known(h.Wind) + known(h.Cloud))
	}
	for i, d := range days {
		key.sum += float64(i+1) * (known(d.High) + 3*known(d.Low))
	}
	if p.scene != nil && key == p.made {
		return p.scene
	}
	reach := f.hours[len(f.hours)-1].At.Sub(f.now).Hours()
	l := arrange(vw, vh, lanesIn(f.hours), float32(reach), tiles, span)
	p.scene, p.made = compose(f, l), key
	return p.scene
}

func dayStart(day, in time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, in.Location())
}

// on is the forecast for one whole day after today: its own hours as far as the service gives
// them, and the day's low and high beyond that.
func (f forecast) on(tile int) (forecast, bool) {
	if tile < 0 || tile >= len(f.days) {
		return f, false
	}
	d := f.days[tile]
	start := dayStart(d.Date, f.now)
	if !start.After(f.now) {
		return f, false
	}
	var hours []weather.Hour
	for _, h := range f.hours {
		if h.At.Before(start) {
			continue
		}
		last := start
		if len(hours) > 0 {
			last = hours[len(hours)-1].At
		}
		if h.At.Sub(last) > time.Hour {
			break
		}
		hours = append(hours, h)
	}
	sure := 0.0
	if n := len(hours); n > 0 {
		sure = hours[n-1].At.Sub(start).Hours()
	}
	f.now, f.day, f.sure = start, true, sure
	if sure >= landscapeHours {
		f.hours = hours
		return f, true
	}
	if d.High == nil || d.Low == nil {
		return f, false
	}
	around := append([]weather.Day{}, f.days[max(tile-1, 0):min(tile+2, len(f.days))]...)
	if tile == len(f.days)-1 {
		next := d
		next.Date = d.Date.AddDate(0, 0, 1)
		around = append(around, next)
	}
	const settle = 2 * time.Hour
	known := len(hours)
	for _, h := range fromDays(start, around) {
		if known == 0 || h.At.Sub(hours[known-1].At) > settle {
			hours = append(hours, h)
		}
	}
	f.hours = hours
	return f, true
}

func (p *Page) touch(s *scene) gogui.View {
	pick := func(w *gogui.Window, x float32) {
		if s.vague() {
			return
		}
		p.mu.Lock()
		p.picked = float64(s.l.hour(x))
		if s.day {
			p.picked = min(p.picked, s.sure)
		}
		p.mu.Unlock()
		w.InvalidateLayout()
	}
	return gogui.Column(gogui.ContainerCfg{
		ID:     "weather-touch",
		Sizing: gogui.FillFill,
		OnGesture: func(e gogui.EventCtx) {
			x, y := e.Event.CentroidX, e.Event.CentroidY
			switch e.Event.GestureType {
			case gogui.GestureTap:
				p.tap(s, x, y)
				e.Window.InvalidateLayout()
			case gogui.GesturePan:
				if e.Event.GesturePhase != gogui.GesturePhaseBegan &&
					e.Event.GesturePhase != gogui.GesturePhaseChanged {
					p.held.End(e.Window, 0)
					break
				}
				if !p.held.Active() {
					p.held.Begin(e.Window, p.letGo)
				}
				pick(e.Window, x)
			case gogui.GestureSwipe:
				p.held.End(e.Window, 0)
			default:
				return
			}
			e.Consume()
		},
	})
}

func (p *Page) letGo(w *gogui.Window, _ float32) {
	p.mu.Lock()
	p.picked = 0
	p.mu.Unlock()
	w.InvalidateLayout()
}

func (p *Page) tap(s *scene, x, y float32) {
	i := s.l.tileAt(x, y)
	if i < 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.picked = 0
	if _, ok := p.base.on(i); !ok || p.tile == i {
		p.tile = -1
		return
	}
	p.tile = i
}

func (s *scene) crossings() []astro.Crossing {
	if !s.located || s.daily {
		return nil
	}
	to := s.now.Add(time.Duration(float64(s.l.hours) * float64(time.Hour)))
	return astro.Crossings(s.now, to, s.lat, s.lon)
}

// vague reports whether the page is a day the service gives no hours for.
func (f forecast) vague() bool { return f.day && f.sure < 1 }

// marked is the day to outline: the picked one, or today.
func (s *scene) marked(tile int) int {
	if tile >= 0 && s.day {
		return tile
	}
	for i, d := range s.days {
		if dayStart(d.Date, s.now).Equal(dayStart(s.now, s.now)) {
			return i
		}
	}
	return -1
}
