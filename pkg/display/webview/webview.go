// Package webview is a web page from the engine, drawn and touched like any other view.
package webview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"strings"
	"sync"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/compositor"
	backend "github.com/ygelfand/libcountertop/pkg/display/gogui"
	"github.com/ygelfand/libcountertop/pkg/display/theme"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/media/cast/engine"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
	"github.com/ygelfand/libcountertop/pkg/runtime/service"
)

const (
	retryFirst = 5 * time.Second
	retryMost  = time.Minute
)

// Card is what shows in place of the page until it has a picture.
type Card struct {
	Mark   string
	Line   string
	Detail string
}

type Options struct {
	Name   string
	Engine *engine.Host
	// Address is the page to show; the view follows it when it changes. Without one, Go decides.
	Address func() string
	// Prepare runs before each page opens.
	Prepare func(context.Context) error
	// Scripts run in every document before its own.
	Scripts func() []string
	// Bindings are the functions a page can call, by name.
	Bindings map[string]func(ctx context.Context, page *engine.Hidable, payload string)
	Loaded   func(ctx context.Context, page *engine.Hidable)
	// Opened runs once a page is ready, before it goes anywhere.
	Opened func(ctx context.Context, page *engine.Hidable) error
	// Event gets every event of the page.
	Event func(ctx context.Context, page *engine.Hidable, e engine.Event)
	// Card covers the page while it loads or fails; without one the engine's own error page shows.
	Card   func(failed bool) Card
	Redraw func()
}

type View struct {
	o    Options
	live *backend.Live

	mu       sync.Mutex
	stop     context.CancelFunc
	page     *engine.Hidable
	shown    string
	at       string
	w, h     int
	down     bool
	field    bool
	pictured bool
	scheme   string
	failed   bool
	healing  bool
	wait     time.Duration
	retry    *time.Timer
	hidden   bool
}

func New(o Options) *View {
	return &View{o: o, live: backend.NewLive("web-" + o.Name)}
}

func (v *View) Shown() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return !v.hidden
}

func (v *View) SetShown(shown bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.hidden != shown {
		return
	}
	v.hidden = !shown
	if v.page != nil {
		show(v.page, shown)
	}
}

func show(page *engine.Hidable, shown bool) {
	if shown {
		_ = page.Show()
		return
	}
	_ = page.Hide(background())
}

func background() color.Color {
	bg := gogui.CurrentTheme().Cfg.ColorBackground
	return color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: 0xff}
}

func (v *View) On() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.stop != nil
}

func (v *View) Restart() {
	if v.On() {
		v.Set(false)
		v.Set(true)
	}
}

func (v *View) Set(on bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch {
	case on && v.stop == nil:
		ctx, stop := context.WithCancel(context.Background())
		v.stop = stop
		name := v.o.Name + " page"
		safe.Go(name, func() { _ = service.Keep(ctx, name, v.session) })
	case !on && v.stop != nil:
		v.stop()
		v.stop = nil
	}
}

// Page is the open page, nil while there is none.
func (v *View) Page() *engine.Hidable {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.page
}

func (v *View) Retry() {
	v.mu.Lock()
	page, shown, failed := v.page, v.shown, v.failed
	if failed {
		v.wait = 0
		v.stopRetry()
	}
	v.mu.Unlock()
	if failed && page != nil && shown != "" {
		_ = page.Navigate(shown)
	}
}

func (v *View) Draw(at ui.Rect) gogui.View {
	v.fit(at)
	if v.unreachable() {
		return v.picture(at, gogui.ContainerCfg{
			ID: "web-" + v.o.Name,
			OnClick: func(e gogui.EventCtx) {
				v.Retry()
				e.Consume()
			},
		})
	}
	touch := func(down bool) func(gogui.EventCtx) {
		return func(e gogui.EventCtx) {
			v.touch(e, at, down)
			e.Consume()
		}
	}
	move := func(e gogui.EventCtx) {
		if v.Pressed() {
			v.touch(e, at, true)
			e.Consume()
		}
	}
	return v.picture(at, gogui.ContainerCfg{
		ID:          "web-" + v.o.Name,
		OnMouseDown: touch(true),
		OnMouseMove: move,
		OnMouseUp:   touch(false),
	})
}

// Saver draws the page as a picture whose first touch wakes the screen.
func (v *View) Saver(at ui.Rect, wake func()) gogui.View {
	v.fit(at)
	return v.picture(at, gogui.ContainerCfg{
		ID: "web-" + v.o.Name,
		OnClick: func(e gogui.EventCtx) {
			wake()
			e.Consume()
		},
	})
}

func (v *View) picture(at ui.Rect, cfg gogui.ContainerCfg) gogui.View {
	cfg.Sizing = gogui.FixedFixed
	cfg.Width, cfg.Height = float32(at.W), float32(at.H)
	cfg.Padding = gogui.NoPadding
	v.mu.Lock()
	pictured, failed := v.pictured, v.failed
	v.mu.Unlock()
	if pictured && !failed {
		cfg.Content = []gogui.View{
			gogui.Image(
				gogui.ImageCfg{Src: v.live.Src(), Width: float32(at.W), Height: float32(at.H)},
			),
		}
		return gogui.Column(cfg)
	}
	cfg.HAlign, cfg.VAlign = gogui.HAlignCenter, gogui.VAlignMiddle
	cfg.Spacing = gogui.SpacingLarge
	cfg.Color = gogui.CurrentTheme().Cfg.ColorBackground
	if v.o.Card != nil {
		cfg.Content = v.o.Card(failed).draw(at)
	}
	return gogui.Column(cfg)
}

func (c Card) draw(at ui.Rect) []gogui.View {
	mark := float32(min(at.W, at.H)) / 5
	big := gogui.CurrentTheme().Cfg.TextStyleDef
	big.Size *= 1.4
	big.Align = gogui.TextAlignCenter
	small := widgets.Secondary()
	small.Align = gogui.TextAlignCenter
	words := []gogui.View{
		gogui.Text(gogui.TextCfg{Text: c.Line, TextStyle: big, Mode: gogui.TextModeWrap}),
	}
	if c.Detail != "" {
		words = append(
			words,
			gogui.Text(gogui.TextCfg{Text: c.Detail, TextStyle: small, Mode: gogui.TextModeWrap}),
		)
	}
	return []gogui.View{
		gogui.Svg(gogui.SvgCfg{ID: "web-mark", SvgData: c.Mark, Width: mark, Height: mark}),
		gogui.Column(gogui.ContainerCfg{
			Sizing:  gogui.FixedFit,
			Width:   float32(at.W) * 0.6,
			Padding: gogui.NoPadding,
			Spacing: gogui.SpacingMedium,
			HAlign:  gogui.HAlignCenter,
			Content: words,
		}),
	}
}

func (v *View) address() string {
	if v.o.Address != nil {
		return v.o.Address()
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.at
}

// Go opens an address in the page.
func (v *View) Go(address string) {
	v.mu.Lock()
	v.at, v.shown = address, address
	page := v.page
	v.mu.Unlock()
	if page != nil {
		_ = page.Navigate(address)
	}
}

// Location is the address the page is at now.
func (v *View) Location() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.at
}

func (v *View) moved(raw json.RawMessage) {
	var e struct {
		Info struct {
			URL string `json:"url"`
		} `json:"targetInfo"`
	}
	if json.Unmarshal(raw, &e) != nil || !strings.HasPrefix(e.Info.URL, "http") {
		return
	}
	v.mu.Lock()
	changed := v.at != e.Info.URL
	v.at = e.Info.URL
	if v.o.Address == nil {
		v.shown = v.at
	}
	v.mu.Unlock()
	if changed {
		v.redraw()
	}
}

func (v *View) fit(at ui.Rect) {
	want := v.address()
	v.mu.Lock()
	page := v.page
	changed := at.W != v.w || at.H != v.h
	v.w, v.h = at.W, at.H
	moved := page != nil && want != "" && want != v.shown
	if moved {
		v.shown = want
	}
	scheme := currentScheme()
	recolor := page != nil && scheme != v.scheme
	if recolor {
		v.scheme = scheme
	}
	v.mu.Unlock()
	if page == nil {
		return
	}
	if changed && at.W > 0 && at.H > 0 {
		page.Window.Resize(at.W, at.H)
	}
	if recolor {
		_ = page.Call("Emulation.setEmulatedMedia", colors(scheme))
	}
	if moved {
		_ = page.Navigate(want)
	}
}

func currentScheme() string {
	bg := gogui.CurrentTheme().Cfg.ColorBackground
	if theme.Dark(theme.Color{R: bg.R, G: bg.G, B: bg.B}) {
		return "dark"
	}
	return "light"
}

func colors(scheme string) map[string]any {
	return map[string]any{
		"features": []map[string]string{{"name": "prefers-color-scheme", "value": scheme}},
	}
}

type call struct {
	method string
	params any
}

func (v *View) setup(scheme string) []call {
	calls := []call{
		{"Runtime.enable", nil},
		{"Page.enable", nil},
		{"Runtime.addBinding", map[string]any{"name": focus}},
	}
	for name := range v.o.Bindings {
		calls = append(calls, call{"Runtime.addBinding", map[string]any{"name": name}})
	}
	scripts := []string{keyboard}
	if v.o.Scripts != nil {
		scripts = append(scripts, v.o.Scripts()...)
	}
	for _, s := range scripts {
		calls = append(
			calls,
			call{"Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": s}},
		)
	}
	return append(calls, call{"Emulation.setEmulatedMedia", colors(scheme)})
}

func (v *View) session(ctx context.Context) error {
	if v.o.Prepare != nil {
		if err := v.o.Prepare(ctx); err != nil {
			return err
		}
	}
	page, err := v.o.Engine.OpenHidable(ctx, v.o.Name, background())
	if err != nil {
		return err
	}
	defer func() { _ = page.Close() }()
	defer page.Events.Listen(func(e engine.Event) { v.event(ctx, page, e) })()
	defer page.Window.Frames.Listen(v.frame)()
	scheme := currentScheme()
	for _, c := range v.setup(scheme) {
		if _, err := page.Request(ctx, c.method, c.params); err != nil {
			return fmt.Errorf("webview: %s: %w", c.method, err)
		}
	}

	if v.o.Opened != nil {
		if err := v.o.Opened(ctx, page); err != nil {
			return err
		}
	}

	shown := v.address()
	v.mu.Lock()
	v.page, v.shown, v.scheme = page, shown, scheme
	w, h := v.w, v.h
	show(page, !v.hidden)
	v.mu.Unlock()
	defer func() {
		v.mu.Lock()
		if v.page == page {
			v.page, v.shown, v.pictured, v.failed, v.healing, v.wait = nil, "", false, false, false, 0
			v.scheme, v.field = "", false
			v.stopRetry()
		}
		v.mu.Unlock()
	}()
	if w > 0 && h > 0 {
		page.Window.Resize(w, h)
	}
	if shown != "" {
		if err := page.Navigate(shown); err != nil {
			return err
		}
	}
	select {
	case <-page.Done():
		return errors.New("webview: the page closed")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (v *View) event(ctx context.Context, page *engine.Hidable, e engine.Event) {
	if v.o.Event != nil {
		v.o.Event(ctx, page, e)
	}
	switch e.Method {
	case "Target.targetInfoChanged":
		v.moved(e.Params)
	case "Page.frameNavigated":
		v.navigated(page, e.Params)
	case "Page.loadEventFired":
		if v.o.Loaded != nil {
			safe.Go(v.o.Name+" page loaded", func() { v.o.Loaded(ctx, page) })
		}
	case "Runtime.bindingCalled":
		var call struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal(e.Params, &call) != nil {
			return
		}
		if call.Name == focus {
			v.typing(call.Payload == "1")
			return
		}
		if bound := v.o.Bindings[call.Name]; bound != nil {
			bound(ctx, page, call.Payload)
		}
	}
}

// Run calls a function the view's scripts defined in the page.
func Run(page *engine.Hidable, call string) {
	_ = page.Call("Runtime.evaluate", map[string]any{"expression": "window." + call})
}

func (v *View) navigated(page *engine.Hidable, raw json.RawMessage) {
	var nav struct {
		Frame struct {
			ParentID    string `json:"parentId"`
			Unreachable string `json:"unreachableUrl"`
		} `json:"frame"`
	}
	if json.Unmarshal(raw, &nav) != nil || nav.Frame.ParentID != "" {
		return
	}
	v.typing(false)
	if v.o.Card == nil {
		return
	}
	v.mu.Lock()
	v.stopRetry()
	if nav.Frame.Unreachable == "" {
		v.healing, v.wait = v.failed, 0
		v.mu.Unlock()
		return
	}
	v.failed, v.healing = true, false
	wait := max(v.wait, retryFirst)
	v.wait = min(wait*2, retryMost)
	v.retry = time.AfterFunc(wait, func() { v.again(page) })
	v.mu.Unlock()
	slog.Warn(
		"a web page did not load",
		"page", v.o.Name, "url", nav.Frame.Unreachable, "retry", wait,
	)
	v.redraw()
}

func (v *View) again(page *engine.Hidable) {
	v.mu.Lock()
	current, shown := v.page == page, v.shown
	v.mu.Unlock()
	if current && shown != "" {
		_ = page.Navigate(shown)
	}
}

func (v *View) stopRetry() {
	if v.retry != nil {
		v.retry.Stop()
		v.retry = nil
	}
}

func (v *View) unreachable() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.failed
}

func (v *View) redraw() {
	if v.o.Redraw != nil {
		v.o.Redraw()
	}
}

func (v *View) frame(f compositor.Frame) {
	v.mu.Lock()
	healed := v.healing
	if healed {
		v.failed, v.healing = false, false
	}
	v.mu.Unlock()
	if f.Graphic != nil {
		v.live.Show(f.Graphic)
	} else {
		damage := f.Damage
		if healed {
			damage = []image.Rectangle{image.Rect(0, 0, f.Width, f.Height)}
		}
		for _, r := range damage {
			if !r.Empty() {
				v.live.WriteBGRA(f.Width, f.Height, r, f.Pixels, f.Stride)
			}
		}
	}
	v.mu.Lock()
	v.pictured = true
	v.mu.Unlock()
	v.redraw()
}

// Pressed is whether a finger is on the page.
func (v *View) Pressed() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.down
}

// Lift ends a touch whose finger left the view before it rose.
func (v *View) Lift() {
	v.mu.Lock()
	was, page := v.down, v.page
	v.down = false
	v.mu.Unlock()
	if was && page != nil {
		page.Window.TouchUp(0)
	}
}

func (v *View) touch(e gogui.EventCtx, at ui.Rect, down bool) {
	v.mu.Lock()
	was := v.down
	v.down = down
	page := v.page
	v.mu.Unlock()
	if page == nil || e.Event == nil || at.W == 0 || at.H == 0 {
		return
	}
	w, h := page.Window.Size()
	x := float64(e.Event.MouseX) * float64(w) / float64(at.W)
	y := float64(e.Event.MouseY) * float64(h) / float64(at.H)
	switch {
	case down && !was:
		page.Window.TouchDown(0, x, y)
	case down:
		page.Window.TouchMotion(0, x, y)
	case was:
		page.Window.TouchUp(0)
	}
}
