package browserapp

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"
	"unicode"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/icons"
	"github.com/ygelfand/libcountertop/pkg/display/style"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/display/webview"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/media/cast/engine"
	"github.com/ygelfand/libcountertop/pkg/say"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

const (
	barUnits  = 1.3
	barLeft   = 1.1
	tileUnits = 3.6
	tileShape = 0.78
)

var tints = []gogui.Color{
	gogui.RGB(0x2d, 0x6c, 0xdf), gogui.RGB(0x1f, 0x8a, 0x70), gogui.RGB(0xb0, 0x4a, 0x5a),
	gogui.RGB(0x7a, 0x4f, 0xc2), gogui.RGB(0xb8, 0x6b, 0x1e), gogui.RGB(0x3f, 0x6b, 0x7d),
}

func pick(page *engine.Hidable, at int) {
	webview.Run(page, fmt.Sprintf("countertopPick(%d)", at))
}

func (a *App) startPage(w *gogui.Window) gogui.View {
	saved := a.o.Browser.read().Pages
	body := []gogui.View{a.field(w, "browser-start", say.T("browser.address"))}
	if len(saved) == 0 {
		hint := widgets.Secondary()
		hint.Align = gogui.TextAlignCenter
		body = append(body, gogui.Column(gogui.ContainerCfg{
			Sizing: gogui.FillFill, Padding: gogui.PaddingLarge,
			HAlign: gogui.HAlignCenter, VAlign: gogui.VAlignMiddle,
			Content: []gogui.View{gogui.Text(gogui.TextCfg{
				Text: say.T("browser.nothing"), TextStyle: hint, Mode: gogui.TextModeWrap,
			})},
		}))
	} else {
		body = append(body, a.tiles(w, saved))
	}
	return gogui.Column(gogui.ContainerCfg{
		Sizing:  gogui.FillFill,
		Padding: gogui.NoPadding,
		Spacing: gogui.SpacingLarge,
		Content: body,
	})
}

func (a *App) tiles(w *gogui.Window, saved []schema.WebPage) gogui.View {
	width := widgets.PageWidth(w) - style.Reach()*0.4
	gap := gogui.CurrentTheme().Cfg.SpacingMedium
	per := max(2, int((width+gap)/(style.Reach()*tileUnits+gap)))
	side := (width - gap*float32(per-1)) / float32(per)
	tiles := make([]gogui.View, 0, len(saved))
	for i, p := range saved {
		tiles = append(tiles, a.tile(w, i, p, side, side*tileShape))
	}
	return gogui.Column(gogui.ContainerCfg{
		ID: "browser-pages", Sizing: gogui.FillFill, Padding: gogui.NoPadding,
		Scrollable: true, ScrollMode: gogui.ScrollVerticalOnly, OnGesture: a.o.UI.HoldStill,
		Content: []gogui.View{gogui.Wrap(gogui.ContainerCfg{
			Sizing: gogui.FillFit, Padding: gogui.NoPadding, Spacing: gogui.SpacingMedium,
			Content: tiles,
		})},
	})
}

func initial(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	return "•"
}

func tint(address string) gogui.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(site(address)))
	return tints[h.Sum32()%uint32(len(tints))]
}

// mark is a page's icon, or its name's first letter while there is none.
func (a *App) mark(p schema.WebPage, letter gogui.TextStyle) gogui.View {
	side := style.Reach() * 0.8
	from := p.Icon
	if from == "" {
		from = home(p.Address) + "/favicon.ico"
	}
	src := a.icons.Src(from, int(side))
	if src == "" {
		return gogui.Label(initial(p.Name), letter)
	}
	return gogui.Row(gogui.ContainerCfg{
		Width: side * 1.25, Height: side * 1.25, Sizing: gogui.FixedFixed,
		Padding: gogui.NoPadding, Radius: gogui.RadiusMedium, Color: gogui.RGB(0xff, 0xff, 0xff),
		HAlign: gogui.HAlignCenter, VAlign: gogui.VAlignMiddle,
		Content: []gogui.View{gogui.Image(gogui.ImageCfg{Src: src, Width: side, Height: side})},
	})
}

func (a *App) tile(w *gogui.Window, i int, p schema.WebPage, width, height float32) gogui.View {
	big, name := gogui.CurrentTheme().TextStyleDisplay, gogui.CurrentTheme().Cfg.TextStyleDef
	small := widgets.Secondary()
	white := gogui.RGB(0xff, 0xff, 0xff)
	big.Color, name.Color, small.Color = white, white, white.WithOpacity(0.75)
	room := width - style.Reach()*0.5
	return a.o.UI.Toolkit.Pressable(gogui.Column, gogui.ContainerCfg{
		ID: fmt.Sprintf("browser-page-%d", i), Width: width, Height: height,
		Sizing: gogui.FixedFixed, Radius: gogui.RadiusLarge, Color: tint(p.Address), Clip: true,
		Padding: gogui.PaddingMedium, Spacing: gogui.SpacingTight,
		HAlign: gogui.HAlignCenter, VAlign: gogui.VAlignMiddle,
		Content: []gogui.View{
			a.mark(p, big),
			gogui.Label(widgets.Ellipsize(w, p.Name, name, room), name),
			gogui.Label(widgets.Ellipsize(w, site(p.Address), small, room), small),
		},
	}, func(e gogui.EventCtx) {
		a.open(p.Address)
		e.Consume()
	})
}

func (a *App) field(w *gogui.Window, id, hint string) gogui.View {
	a.mu.Lock()
	typed := a.typed
	a.mu.Unlock()
	submit := func() {
		a.mu.Lock()
		typed := a.typed
		a.mu.Unlock()
		w.QueueCommand(func(w *gogui.Window) { w.ClearFocus() })
		a.open(a.o.Browser.resolve(typed))
	}
	return a.o.UI.Editor.Acting(a.o.UI.Kit(), gogui.InputCfg{
		ID: id, Text: typed, Placeholder: hint, Sizing: gogui.FillFit,
		OnTextChanged: func(text string, e gogui.EventCtx) {
			a.mu.Lock()
			a.typed = text
			a.mu.Unlock()
			e.Window.InvalidateLayout()
		},
		OnEnter: func(e gogui.EventCtx) {
			submit()
			e.Consume()
		},
		OnBlur: func(gogui.EventCtx) {
			a.mu.Lock()
			a.typed = ""
			a.mu.Unlock()
		},
	}, say.T("browser.go"), submit)
}

func (a *App) webPage(w *gogui.Window) gogui.View {
	vw, vh := w.WindowSize()
	page := a.web.page
	a.mu.Lock()
	if !page.Pressed() {
		a.barHidden = a.barAway
	}
	away, box, plain := a.barHidden, a.dialog, a.plain
	notice := ""
	if time.Since(a.noticed) < noticeFor {
		notice = a.notice
	}
	a.mu.Unlock()
	typing := page.Typing()
	at := ui.Rect{W: vw, H: vh}
	var layers []gogui.View
	if !plain && (!away || typing) {
		at.Y = int(style.Reach() * barUnits)
		at.H -= at.Y
		layers = append(layers, widgets.Placed(ui.Rect{W: vw, H: at.Y}, a.bar(w)))
	}
	if top := int(a.o.UI.Editor.Top); typing && top > at.Y && top < vh {
		at.H = top - at.Y
	}
	layers = append(layers, widgets.Placed(at, page.Draw(at)))
	if plain {
		layers = append(layers, widgets.LeaveCorner(
			a.o.UI.Presses.Pressable, "browser-close", widgets.CornerFloating, 1, a.leave,
		))
	}
	if notice != "" {
		layers = append(layers, a.pill(vw, vh, notice))
	}
	if box != nil {
		layers = append(layers, a.message(vw, vh, *box))
	}
	return gogui.Column(gogui.ContainerCfg{
		ID: "browser", Sizing: gogui.FillFill, Padding: gogui.NoPadding,
		Color: gogui.CurrentTheme().Cfg.ColorBackground, Content: layers,
		OnMouseUp: func(gogui.EventCtx) { page.Lift() },
	})
}

func (a *App) bar(w *gogui.Window) gogui.View {
	address := a.web.page.Location()
	a.mu.Lock()
	loading := a.loading
	a.mu.Unlock()
	turn, star := "mdi:refresh", "mdi:star-outline"
	if loading {
		turn = "mdi:close"
	}
	if a.o.Browser.saved(address) {
		star = "mdi:star"
	}
	return gogui.Row(gogui.ContainerCfg{
		Sizing: gogui.FillFill, VAlign: gogui.VAlignMiddle, Spacing: gogui.SpacingSmall,
		Padding: gogui.NewPadding(0, style.Reach()*0.2, 0, style.Reach()*barLeft),
		Color:   gogui.CurrentTheme().Cfg.ColorPanel,
		Content: []gogui.View{
			a.key("browser-back", "mdi:arrow-left", a.back),
			a.key("browser-reload", turn, a.reload),
			a.key("browser-home", "mdi:home-outline", a.leave),
			a.field(w, "browser-address", site(address)),
			a.key("browser-star", star, func() { a.star(address) }),
		},
	})
}

func (a *App) key(id, glyph string, do func()) gogui.View {
	side := style.Reach()
	st := gogui.CurrentTheme().TextStyleIconMedium
	st.Family, st.Size = icons.Family, side*0.55
	return a.o.UI.Toolkit.Pressable(gogui.Row, gogui.ContainerCfg{
		ID: id, Width: side, Height: side, Sizing: gogui.FixedFixed, Radius: gogui.RadiusLarge,
		Padding: gogui.NoPadding, HAlign: gogui.HAlignCenter, VAlign: gogui.VAlignMiddle,
		Content: []gogui.View{gogui.Label(icons.Glyph(icons.Named(glyph)), st)},
	}, func(e gogui.EventCtx) {
		do()
		e.Consume()
	})
}

func (a *App) pill(vw, vh int, text string) gogui.View {
	high := int(style.Reach() * 1.1)
	at := ui.Rect{Y: vh - 2*high, W: vw, H: high}
	return widgets.Placed(at, gogui.Row(gogui.ContainerCfg{
		Sizing: gogui.FillFill, Padding: gogui.NoPadding, HAlign: gogui.HAlignCenter,
		Content: []gogui.View{gogui.Row(gogui.ContainerCfg{
			Sizing: gogui.FitFit, Padding: gogui.PaddingMedium, Radius: gogui.RadiusLarge,
			Color:   gogui.CurrentTheme().Cfg.ColorPanel,
			Content: []gogui.View{gogui.Label(text, gogui.CurrentTheme().Cfg.TextStyleDef)},
		})},
	}))
}

// message is a site's own alert or question.
func (a *App) message(vw, vh int, d dialog) gogui.View {
	keys := []gogui.View{
		a.choice("browser-ok", say.T("browser.ok"), true, func() { a.answer(true) }),
	}
	if d.kind != "alert" {
		keys = append(
			[]gogui.View{a.choice("browser-cancel", say.T("common.actions.cancel"), false,
				func() { a.answer(false) })}, keys...)
	}
	address := a.web.page.Location()
	body := gogui.Column(gogui.ContainerCfg{
		Width: float32(vw) * 0.6, Sizing: gogui.FixedFit, Padding: gogui.PaddingLarge,
		Spacing: gogui.SpacingLarge, Radius: gogui.RadiusLarge,
		Color: gogui.CurrentTheme().Cfg.ColorPanel,
		Content: []gogui.View{
			gogui.Label(site(address), widgets.Secondary()),
			gogui.Text(gogui.TextCfg{
				Text:      d.message,
				TextStyle: gogui.CurrentTheme().Cfg.TextStyleDef, Mode: gogui.TextModeWrap,
			}),
			gogui.Row(gogui.ContainerCfg{
				Sizing: gogui.FillFit, Padding: gogui.NoPadding, HAlign: gogui.HAlignRight,
				Spacing: gogui.SpacingMedium, Content: keys,
			}),
		},
	})
	return widgets.Placed(ui.Rect{W: vw, H: vh}, gogui.Column(gogui.ContainerCfg{
		ID: "browser-message", Sizing: gogui.FillFill, Padding: gogui.NoPadding,
		HAlign: gogui.HAlignCenter, VAlign: gogui.VAlignMiddle,
		Color:   gogui.CurrentTheme().Cfg.ColorBackground,
		OnClick: func(e gogui.EventCtx) { e.Consume() },
		Content: []gogui.View{body},
	}))
}

func (a *App) choice(id, label string, on bool, do func()) gogui.View {
	reach := style.Reach()
	cfg := gogui.ContainerCfg{
		ID: id, Sizing: gogui.FitFit, VAlign: gogui.VAlignMiddle,
		Padding: gogui.NewPadding(reach*0.18, reach*0.4, reach*0.18, reach*0.4),
	}
	st := gogui.CurrentTheme().Cfg.TextStyleDef
	a.o.UI.Toolkit.Tab(&cfg, &st, widgets.Chosen(on))
	cfg.Content = []gogui.View{gogui.Label(label, st)}
	return a.o.UI.Toolkit.Pressable(gogui.Row, cfg, func(e gogui.EventCtx) {
		do()
		e.Consume()
	})
}
