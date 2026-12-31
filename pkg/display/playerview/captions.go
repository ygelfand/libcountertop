package playerview

import (
	"strconv"
	"sync"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/captions"
	"github.com/ygelfand/libcountertop/pkg/display/icons"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	videoplayer "github.com/ygelfand/libcountertop/pkg/display/videopage"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/media/subtitles"
	"github.com/ygelfand/libcountertop/pkg/say"
)

const (
	captionsOn  = "mdi:closed-caption"
	captionsOff = "mdi:closed-caption-outline"
	captionLate = 20 * time.Millisecond

	captionsWide = 6
)

type captionTimer struct {
	mu sync.Mutex
	t  *time.Timer
}

func playingCaptions(t any) (subtitles.Playing, bool) {
	c, ok := t.(interface {
		Captions() (subtitles.Playing, bool)
	})
	if !ok {
		return subtitles.Playing{}, false
	}
	p, ok := c.Captions()
	return p, ok && p.Captions != nil
}

func (pv *Renderer) captionControl(t any) (videoControl, bool) {
	p, ok := playingCaptions(t)
	if !ok {
		return videoControl{}, false
	}
	tracks, chosen, _ := p.Captions.State(p.Key)
	if len(tracks) == 0 {
		return videoControl{}, false
	}
	glyph := captionsOff
	if chosen >= 0 {
		glyph = captionsOn
	}
	return videoControl{
		glyph:  icons.Glyph(icons.Named(glyph)),
		family: icons.Family,
		do: func() {
			switch {
			case len(tracks) > 1:
				pv.listCaptions(p.Key)
			case chosen < 0:
				p.Captions.Choose(p.Key, 0)
			default:
				p.Captions.Choose(p.Key, -1)
			}
		},
	}, true
}

// captionChoice is the video whose captions are being chosen, empty when none is.
type captionChoice struct {
	mu  sync.Mutex
	key string
}

func (pv *Renderer) listCaptions(key string) {
	c := &pv.captionChoice
	c.mu.Lock()
	c.key = key
	c.mu.Unlock()
	pv.options.Shell.Redraw()
}

func (pv *Renderer) captionPicker(
	w *gogui.Window,
	page *videoplayer.Page,
	look videoplayer.Look,
) gogui.View {
	p, ok := playingCaptions(look.Controls)
	c := &pv.captionChoice
	c.mu.Lock()
	if !ok || !look.Shown || p.Key != c.key {
		c.key = ""
	}
	key := c.key
	c.mu.Unlock()
	if key == "" {
		return nil
	}
	tracks, chosen, _ := p.Captions.State(key)
	names := append(
		[]string{say.T("subtitles.off")},
		subtitles.Names(tracks, captions.Language)...)

	vw, vh := w.WindowSize()
	theme := gogui.CurrentTheme()
	inside, text := theme.Cfg.PaddingSmall, theme.TextStyleDef
	width := min(reach()*captionsWide, float32(vw)-2*gogui.PadLarge)
	check := theme.TextStyleIconMedium
	check.Family, check.Size, check.Color = icons.Family, text.Size*1.2, theme.Cfg.ColorAccent
	room := width - 2*(inside.Left+inside.Right) - check.Size - theme.Cfg.SpacingSmall

	rows := make([]gogui.View, 0, len(names))
	for i, name := range names {
		row := []gogui.View{
			gogui.Label(widgets.Ellipsize(w, name, text, room), text),
			stretch(),
		}
		if i-1 == chosen {
			row = append(row, gogui.Label(icons.Glyph(icons.Named("mdi:check")), check))
		}
		rows = append(rows, pv.options.UI.Presses.Pressable(gogui.Row, gogui.ContainerCfg{
			ID:      "captions-" + strconv.Itoa(i),
			Height:  reach(),
			Sizing:  gogui.FillFixed,
			Padding: gogui.NewPadding(0, inside.Right, 0, inside.Left),
			Spacing: gogui.SpacingSmall,
			Radius:  gogui.RadiusMedium,
			VAlign:  gogui.VAlignMiddle,
			Content: row,
		}, func(gogui.EventCtx) {
			p.Captions.Choose(key, i-1)
			pv.listCaptions("")
		}))
	}
	list := gogui.Column(gogui.ContainerCfg{
		ID:         "captions-list",
		Sizing:     gogui.FillFit,
		MaxHeight:  float32(vh) - 2*gogui.PadLarge - inside.Top - inside.Bottom - reach(),
		Padding:    gogui.NoPadding,
		Scrollable: true,
		ScrollMode: gogui.ScrollVerticalOnly,
		OnGesture: func(e gogui.EventCtx) {
			page.Linger()
			pv.options.UI.HoldStill(e)
		},
		Content: rows,
	})
	card := gogui.Column(pv.kit.Panel(gogui.ContainerCfg{
		Width:   width,
		Sizing:  gogui.FixedFit,
		Padding: inside,
		Spacing: gogui.SpacingSmall,
		Content: []gogui.View{
			gogui.Label(say.T("subtitles.title"), widgets.Secondary()),
			list,
		},
		OnClick: func(e gogui.EventCtx) { e.Consume() },
		OnGesture: func(e gogui.EventCtx) {
			page.Linger()
			if tapped(e) {
				e.Consume()
			}
		},
	}))
	return widgets.Placed(ui.Rect{W: vw, H: vh}, gogui.Column(gogui.ContainerCfg{
		ID:      "captions-picker",
		Sizing:  gogui.FillFill,
		Padding: gogui.NoPadding,
		HAlign:  gogui.HAlignCenter,
		VAlign:  gogui.VAlignMiddle,
		OnClick: func(e gogui.EventCtx) {
			pv.listCaptions("")
			e.Consume()
		},
		Content: []gogui.View{card},
	}))
}

func (pv *Renderer) captionLine(w *gogui.Window, t any, vw, vh int, shown bool) gogui.View {
	p, ok := playingCaptions(t)
	if !ok {
		return nil
	}
	text, until, changes := p.Captions.Line(p.Key, p.At)
	if changes {
		pv.redrawIn(until + captionLate)
	}
	return captions.Line(w, text, vw, vh, shown)
}

func (pv *Renderer) redrawIn(d time.Duration) {
	c := &pv.captionTimer
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.t != nil {
		c.t.Stop()
	}
	c.t = time.AfterFunc(d, pv.options.Shell.Redraw)
}
