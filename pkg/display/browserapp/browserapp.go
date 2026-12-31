// Package browserapp is the Browser app: saved pages, and any web page from the engine.
package browserapp

import (
	"context"
	_ "embed"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ygelfand/libcountertop/pkg/display/apps"
	"github.com/ygelfand/libcountertop/pkg/display/covers"
	"github.com/ygelfand/libcountertop/pkg/display/navigation"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/webview"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/fetch"
	"github.com/ygelfand/libcountertop/pkg/media/cast/engine"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
	"github.com/ygelfand/libcountertop/pkg/say"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

//go:embed page.js
var pageScript string

//go:embed icon.js
var iconScript string

const (
	binding    = "countertopBrowser"
	callLimit  = 10 * time.Second
	noticeFor  = 4 * time.Second
	soundEvery = 5 * time.Second
	soundKeeps = 20 * time.Second

	addressMost = 2048
)

type Options struct {
	UI      *widgets.UI
	Shell   *shell.Shell
	Browser *Browser
	Apps    *apps.Apps
	Redraw  func()
}

// Start is the page with the address field and the saved pages.
type Start struct{}

func (*Start) Covers() bool { return true }

func (*Start) Timeout() time.Duration { return shell.AppTimeout }

// Web is an open web page.
type Web struct{ page *webview.View }

func (*Web) Covers() bool { return true }

func (*Web) Timeout() time.Duration { return shell.AppTimeout }

func (w *Web) Page() *webview.View { return w.page }

type dialog struct {
	kind    string
	message string
}

type App struct {
	o     Options
	start *Start
	web   *Web
	icons *covers.Covers

	mu      sync.Mutex
	stop    context.CancelFunc
	typed   string
	loading bool
	barAway bool
	// barHidden follows barAway once no finger is on the page.
	barHidden bool
	frame     string
	dialog    *dialog
	notice    string
	noticed   time.Time
	list      shell.View
	// plain is an open web app, which has no bar.
	plain  bool
	placed [schema.WebAppSlots]schema.WebApp
}

func New(o Options) *App {
	a := &App{o: o, start: &Start{}, icons: covers.New(covers.Options{
		Prefix: "browser", Get: fetch.Picture, Redraw: o.Redraw, Keep: pagesMost,
	})}
	a.web = &Web{page: webview.New(webview.Options{
		Name:    "browser",
		Engine:  o.Browser.o.Engine,
		Scripts: func() []string { return []string{pageScript} },
		Bindings: map[string]func(context.Context, *engine.Hidable, string){
			binding: func(_ context.Context, page *engine.Hidable, said string) {
				a.told(page, said)
			},
		},
		Opened: opened,
		Loaded: a.loaded,
		Event:  a.event,
		Redraw: o.Redraw,
	})}
	o.Shell.Changed.Listen(func(shell.Change) { a.follow() })
	o.Browser.Changed.Listen(func(struct{}) { a.placeApps() })
	a.placeApps()
	return a
}

func (a *App) App() apps.App {
	return apps.App{
		ID:   schema.AppBrowser,
		Name: func() string { return say.T("browser.app") },
		Icon: "mdi:web",
		Open: func() { a.o.Shell.Push(a.start) },
	}
}

func (a *App) Screen(v shell.View) *navigation.Screen {
	switch v {
	case a.start:
		return &navigation.Screen{
			Title: say.T("browser.app"), View: v, Build: a.startPage, Fixed: true,
			Settings: func() { a.o.Shell.OpenSettings(SettingsPage(a.o.Browser, a.o.Shell)) },
		}
	case a.web:
		return &navigation.Screen{View: v, Build: a.webPage, Clear: true, Fixed: true}
	}
	return nil
}

func (a *App) open(address string) { a.show(address, false) }

func (a *App) show(address string, plain bool) {
	if address == "" {
		return
	}
	if slices.Contains(a.o.Shell.Views(), shell.View(a.web)) && !a.o.Shell.Visible(a.web) {
		a.leave()
	}
	a.mu.Lock()
	a.typed, a.loading, a.barAway, a.dialog, a.plain = "", true, false, nil, plain
	running := a.stop != nil
	var ctx context.Context
	if !running {
		ctx, a.stop = context.WithCancel(context.Background())
	}
	a.mu.Unlock()
	a.web.page.Go(address)
	a.web.page.Set(true)
	if running {
		a.o.Redraw()
		return
	}
	hold := a.o.Shell.Hold(a.web)
	hold.Keep(false)
	safe.Go("browser sound", func() { a.stayUp(ctx, hold) })
}

// stayUp keeps the page on the screen while it plays sound.
func (a *App) stayUp(ctx context.Context, hold *shell.Hold) {
	tick := time.NewTicker(soundEvery)
	defer tick.Stop()
	kept := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if on := time.Since(a.o.Browser.o.Engine.Heard()) < soundKeeps; on != kept {
			kept = on
			hold.Keep(on)
		}
	}
}

func (a *App) follow() {
	open := slices.Contains(a.o.Shell.Views(), shell.View(a.web))
	a.mu.Lock()
	stop, list := a.stop, a.list
	if !open {
		a.stop = nil
	}
	a.mu.Unlock()
	if stop == nil {
		return
	}
	if !open {
		stop()
		a.web.page.Set(false)
		return
	}
	a.web.page.SetShown(a.o.Shell.Visible(a.web) || list != nil && a.o.Shell.Top() == list)
}

func (a *App) leave() { a.o.Shell.Remove(a.web) }

func (a *App) back() {
	page := a.web.page.Page()
	if page == nil {
		a.leave()
		return
	}
	safe.Go("browser back", func() {
		ctx, cancel := context.WithTimeout(context.Background(), callLimit)
		defer cancel()
		id, ok := earlier(ctx, page)
		if !ok {
			a.leave()
			return
		}
		_ = page.Call("Page.navigateToHistoryEntry", map[string]any{"entryId": id})
	})
}

func earlier(ctx context.Context, page *engine.Hidable) (id int, ok bool) {
	raw, err := page.Request(ctx, "Page.getNavigationHistory", nil)
	if err != nil {
		return 0, false
	}
	var past struct {
		At      int `json:"currentIndex"`
		Entries []struct {
			ID  int    `json:"id"`
			URL string `json:"url"`
		} `json:"entries"`
	}
	if json.Unmarshal(raw, &past) != nil || past.At < 1 || past.At > len(past.Entries) {
		return 0, false
	}
	e := past.Entries[past.At-1]
	return e.ID, strings.HasPrefix(e.URL, "http")
}

func (a *App) star(address string) {
	page := a.web.page.Page()
	if page == nil {
		return
	}
	safe.Go("browser star", func() {
		ctx, cancel := context.WithTimeout(context.Background(), callLimit)
		defer cancel()
		info, err := page.Info(ctx)
		if err != nil {
			slog.Warn("the page to save has no title", "err", err)
		}
		a.o.Browser.star(address, info.Title, icon(ctx, page))
		a.o.Redraw()
	})
}

func icon(ctx context.Context, page *engine.Hidable) string {
	found, err := page.Eval(ctx, iconScript)
	if err != nil || !strings.HasPrefix(found, "http") || len(found) > addressMost {
		return ""
	}
	return found
}

func (a *App) loaded(ctx context.Context, page *engine.Hidable) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	if address := a.web.page.Location(); a.o.Browser.saved(address) {
		a.o.Browser.dress(address, icon(ctx, page))
	}
}

func (a *App) reload() {
	page := a.web.page.Page()
	if page == nil {
		return
	}
	a.mu.Lock()
	loading := a.loading
	a.loading = !loading
	a.mu.Unlock()
	if loading {
		_ = page.Call("Page.stopLoading", nil)
	} else {
		_ = page.Call("Page.reload", nil)
	}
	a.o.Redraw()
}

func opened(ctx context.Context, page *engine.Hidable) error {
	raw, err := page.Request(ctx, "Runtime.evaluate", map[string]any{
		"expression": "navigator.userAgent", "returnByValue": true,
	})
	if err != nil {
		return err
	}
	var got struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return err
	}
	if _, err := page.Request(ctx, "Emulation.setUserAgentOverride", map[string]any{
		"userAgent": tablet(got.Result.Value), "platform": "Linux armv8l",
	}); err != nil {
		return err
	}
	if _, err := page.Request(
		ctx, "Emulation.setScrollbarsHidden", map[string]any{"hidden": true},
	); err != nil {
		return err
	}
	_, err = page.Request(
		ctx,
		"Page.setInterceptFileChooserDialog",
		map[string]any{"enabled": true},
	)
	return err
}

// tablet is the user agent of the same Chrome on an Android tablet.
func tablet(agent string) string {
	version := "150.0.0.0"
	if _, after, ok := strings.Cut(agent, "Chrome/"); ok {
		version, _, _ = strings.Cut(after, " ")
	}
	return "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" +
		version + " Safari/537.36"
}

func (a *App) event(_ context.Context, page *engine.Hidable, e engine.Event) {
	switch e.Method {
	case "Page.frameNavigated":
		var nav struct {
			Frame struct {
				ID       string `json:"id"`
				ParentID string `json:"parentId"`
			} `json:"frame"`
		}
		if json.Unmarshal(e.Params, &nav) != nil || nav.Frame.ParentID != "" {
			return
		}
		a.set(func() { a.frame, a.barAway, a.dialog = nav.Frame.ID, false, nil })
	case "Page.frameStartedLoading", "Page.frameStoppedLoading":
		var load struct {
			ID string `json:"frameId"`
		}
		if json.Unmarshal(e.Params, &load) != nil {
			return
		}
		on := e.Method == "Page.frameStartedLoading"
		a.set(func() {
			if load.ID == a.frame {
				a.loading = on
			}
		})
	case "Page.downloadWillBegin":
		a.note(say.T("browser.download.refused"))
	case "Page.javascriptDialogOpening":
		var d struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Params, &d) != nil {
			return
		}
		if d.Type == "beforeunload" {
			settle(page, true)
			return
		}
		a.set(func() { a.dialog = &dialog{kind: d.Type, message: d.Message} })
	case "Page.javascriptDialogClosed":
		a.set(func() { a.dialog = nil })
	}
}

func (a *App) set(change func()) {
	a.mu.Lock()
	change()
	a.mu.Unlock()
	a.o.Redraw()
}

func settle(page *engine.Hidable, accept bool) {
	_ = page.Call("Page.handleJavaScriptDialog", map[string]any{"accept": accept})
}

func (a *App) answer(accept bool) {
	if page := a.web.page.Page(); page != nil {
		settle(page, accept)
	}
	a.set(func() { a.dialog = nil })
}

func (a *App) note(text string) {
	a.set(func() { a.notice, a.noticed = text, time.Now() })
	time.AfterFunc(noticeFor, a.o.Redraw)
}

type option struct {
	Text string `json:"text"`
	Off  bool   `json:"off"`
}

func (a *App) told(page *engine.Hidable, said string) {
	var m struct {
		Kind    string   `json:"kind"`
		Down    bool     `json:"down"`
		At      int      `json:"at"`
		Options []option `json:"options"`
	}
	if err := json.Unmarshal([]byte(said), &m); err != nil {
		slog.Debug("a web page said something else", "err", err)
		return
	}
	switch m.Kind {
	case "scroll":
		a.set(func() { a.barAway = m.Down })
	case "choose":
		a.choose(page, m.Options, m.At)
	}
}
