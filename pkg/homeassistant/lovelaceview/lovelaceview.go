package lovelaceview

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ygelfand/libcountertop/pkg/display/icons"
	"github.com/ygelfand/libcountertop/pkg/display/webview"
	"github.com/ygelfand/libcountertop/pkg/media/cast/engine"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
	"github.com/ygelfand/libcountertop/pkg/say"
)

//go:embed bridge.js
var bridge string

const (
	binding    = "countertopAuth"
	setToken   = "externalAuthSetToken"
	revoked    = "externalAuthRevokeToken"
	tokenLimit = 20 * time.Second
)

var ErrClosed = errors.New("lovelaceview: no Home Assistant dashboard is open")

type Token struct {
	URL     string
	Access  string
	Expires time.Duration
}

type Options struct {
	Name    string
	Engine  *engine.Host
	Path    func() string
	Theme   func() string
	Header  func() bool
	Sidebar func() bool
	Token   func(context.Context) (Token, error)
	Hint    func() string
	Redraw  func()
}

// View is a web page signed in to Home Assistant and showing one of its dashboards.
type View struct {
	*webview.View
	o Options

	mu   sync.Mutex
	base string
}

func NewView(o Options) *View {
	v := &View{o: o}
	v.View = webview.New(webview.Options{
		Name:    o.Name,
		Engine:  o.Engine,
		Address: v.address,
		Prepare: v.signIn,
		Scripts: func() []string {
			return []string{v.chromeScript(), bridge, v.themeScript()}
		},
		Bindings: map[string]func(context.Context, *engine.Hidable, string){binding: v.asked},
		Loaded:   forget,
		Card:     v.card,
		Redraw:   o.Redraw,
	})
	return v
}

func (v *View) Reload(ctx context.Context) error {
	page := v.Page()
	if page == nil {
		return ErrClosed
	}
	v.mu.Lock()
	base := v.base
	v.mu.Unlock()
	at, err := url.Parse(base)
	if err != nil {
		return fmt.Errorf("lovelaceview: the Home Assistant address %q: %w", base, err)
	}
	for _, call := range []struct {
		method string
		params any
	}{
		{"Storage.clearDataForOrigin", map[string]any{
			"origin":       at.Scheme + "://" + at.Host,
			"storageTypes": "cache_storage,service_workers",
		}},
		{"Network.clearBrowserCache", nil},
		{"Page.reload", map[string]any{"ignoreCache": true}},
	} {
		if _, err := page.Request(ctx, call.method, call.params); err != nil {
			return fmt.Errorf("lovelaceview: %s: %w", call.method, err)
		}
	}
	return nil
}

func (v *View) Resting(on bool) {
	if page := v.Page(); page != nil {
		webview.Run(page, fmt.Sprintf("countertopResting(%t)", on))
	}
}

func (v *View) card(failed bool) webview.Card {
	if failed {
		return webview.Card{
			Mark:   icons.HomeAssistant,
			Line:   say.T("lovelace.unreachable"),
			Detail: say.T("lovelace.unreachable.retry"),
		}
	}
	line := say.T("lovelace.loading")
	if v.o.Hint != nil {
		if hint := v.o.Hint(); hint != "" {
			line = hint
		}
	}
	return webview.Card{Mark: icons.HomeAssistant, Line: line}
}

func (v *View) chromeScript() string {
	header := v.o.Header != nil && v.o.Header()
	sidebar := v.o.Sidebar != nil && v.o.Sidebar()
	return fmt.Sprintf(
		"window.countertopHeader = %t; window.countertopSidebar = %t;",
		header,
		sidebar,
	)
}

func (v *View) themeScript() string {
	name := ""
	if v.o.Theme != nil {
		name = v.o.Theme()
	}
	if name == "" {
		return `try { localStorage.removeItem("selectedTheme"); } catch (e) {}`
	}
	chosen, _ := json.Marshal(map[string]string{"theme": name})
	quoted, _ := json.Marshal(string(chosen))
	return `try { localStorage.setItem("selectedTheme", ` + string(quoted) + `); } catch (e) {}`
}

func (v *View) address() string {
	v.mu.Lock()
	base := strings.TrimRight(v.base, "/")
	v.mu.Unlock()
	if base == "" {
		return ""
	}
	path := ""
	if v.o.Path != nil {
		path = strings.Trim(v.o.Path(), "/")
	}
	return base + "/" + path + "?external_auth=1"
}

func (v *View) signIn(ctx context.Context) error {
	if v.o.Token == nil {
		return errors.New("lovelaceview: no way to sign in")
	}
	_, err := v.token(ctx)
	return err
}

func (v *View) token(ctx context.Context) (Token, error) {
	t, err := v.o.Token(ctx)
	if err != nil {
		return Token{}, err
	}
	v.mu.Lock()
	v.base = t.URL
	v.mu.Unlock()
	return t, nil
}

func (v *View) asked(ctx context.Context, page *engine.Hidable, payload string) {
	var ask struct {
		Kind     string `json:"kind"`
		Callback string `json:"callback"`
	}
	if json.Unmarshal([]byte(payload), &ask) != nil {
		return
	}
	switch {
	case ask.Kind == "revoke" && ask.Callback == revoked:
		webview.Run(page, revoked+"(true)")
	case ask.Kind == "get" && ask.Callback == setToken:
		safe.Go("dashboard token", func() { v.grant(ctx, page) })
	}
}

func (v *View) grant(ctx context.Context, page *engine.Hidable) {
	if v.o.Token == nil {
		webview.Run(page, setToken+"(false)")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, tokenLimit)
	defer cancel()
	t, err := v.token(ctx)
	if err != nil {
		slog.Warn("the dashboard got no Home Assistant token", "err", err)
		webview.Run(page, setToken+"(false)")
		return
	}
	body, err := json.Marshal(map[string]any{
		"access_token": t.Access,
		"expires_in":   int(t.Expires / time.Second),
	})
	if err != nil {
		webview.Run(page, setToken+"(false)")
		return
	}
	webview.Run(page, fmt.Sprintf("%s(true, %s)", setToken, body))
}

func forget(ctx context.Context, page *engine.Hidable) {
	if _, err := page.Request(ctx, "Page.resetNavigationHistory", nil); err != nil {
		slog.Warn("the dashboard page kept its history", "err", err)
	}
}
