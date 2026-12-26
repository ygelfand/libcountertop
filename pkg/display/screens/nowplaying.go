package screens

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/clockview"
	"github.com/ygelfand/libcountertop/pkg/display/covers"
	"github.com/ygelfand/libcountertop/pkg/display/icons"
	"github.com/ygelfand/libcountertop/pkg/display/idleview"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type NowPlayingTrack struct {
	State    string
	Title    string
	Artist   string
	Album    string
	Picture  string
	Duration float64
	Position float64
}

type NowPlayingOptions struct {
	Visible func() bool

	Now     func() NowPlayingTrack
	Command func(string) error
	Cover   func(context.Context, string) ([]byte, error)
}

func (a *App) nowPlaying(
	w *gogui.Window,
	v *idleview.View,
	t NowPlayingTrack,
) gogui.View {
	vw, vh := w.WindowSize()
	cfg := a.o.Settings()
	pal := a.ui.Palette()

	clockBox := ui.Rect{
		X: vw / 10,
		Y: vh / 25,
		W: vw * 8 / 10,
		H: vh * 43 / 100,
	}

	panelBox := ui.Rect{
		X: vw / 20,
		Y: vh / 2,
		W: vw * 9 / 10,
		H: vh * 44 / 100,
	}

	whole := ui.Rect{W: vw, H: vh}

	layers := []gogui.View{
		widgets.Placed(whole, a.ground(pal.Background)),
	}

	face, ok := clockview.Of(cfg.Idle.Face)
	if !ok {
		face, _ = clockview.Of(schema.DefaultFace)
	}

	r := clockview.Read(
		time.Now(),
		cfg.Screen.Hours == schema.TwentyFourHour,
	)

	if !cfg.Clock.Date {
		r = r.Undated()
	}

	layers = append(layers, widgets.Placed(
		clockBox,
		face.Draw(w, clockBox, r, cfg.Clock.Ink.Over(pal)),
	))

	layers = append(layers, widgets.Placed(
		panelBox,
		a.nowPlayingPanel(w, panelBox, t),
	))

	return gogui.Column(gogui.ContainerCfg{
		ID:      "idle-now-playing",
		Sizing:  gogui.FillFill,
		Padding: gogui.NoPadding,
		Content: layers,
		OnClick: func(e gogui.EventCtx) {
			a.o.Shell.Remove(v)
			e.Consume()
			e.Window.InvalidateLayout()
		},
	})
}

func (a *App) nowPlayingPanel(
	w *gogui.Window,
	box ui.Rect,
	t NowPlayingTrack,
) gogui.View {
	side := float32(box.H) * 0.85
	width := max(float32(1), float32(box.W)-side-40)

	title := gogui.CurrentTheme().Cfg.TextStyleDef
	title.Size *= 1.4
	secondary := widgets.Secondary()

	if a.nowPlayingCovers == nil {
		a.nowPlayingCovers = covers.New(covers.Options{
			Prefix: "ha-now-playing",
			Get:    a.o.NowPlaying.Cover,
			Redraw: func() { a.o.Shell.Redraw() },
		})
	}

	art := gogui.Column(a.ui.Toolkit.Panel(gogui.ContainerCfg{
		Width:  side,
		Height: side,
		Sizing: gogui.FixedFixed,
		HAlign: gogui.HAlignCenter,
		VAlign: gogui.VAlignMiddle,
		Radius: gogui.RadiusLarge,
		Content: []gogui.View{
			gogui.Label("♫", title),
		},
	}))

	if t.Picture != "" && a.o.NowPlaying.Cover != nil {
		if src := a.nowPlayingCovers.Src(t.Picture, int(side)); src != "" {
			art = gogui.Column(gogui.ContainerCfg{
				Width:   side,
				Height:  side,
				Sizing:  gogui.FixedFixed,
				Padding: gogui.NoPadding,
				Radius:  gogui.RadiusLarge,
				Clip:    true,
				Content: []gogui.View{
					gogui.Image(gogui.ImageCfg{
						Src:    src,
						Width:  side,
						Height: side,
					}),
				},
			})
		}
	}

	middle := rune(0xF040A)
	if t.State == "playing" {
		middle = 0xF03E4
	}

	button := func(id string, glyph rune, action string) gogui.View {
		st := gogui.CurrentTheme().TextStyleIconMedium
		st.Family = icons.Family
		st.Size = 32

		return gogui.Column(gogui.ContainerCfg{
			ID:     id,
			Width:  64,
			Height: 48,
			Sizing: gogui.FixedFixed,
			HAlign: gogui.HAlignCenter,
			VAlign: gogui.VAlignMiddle,
			Content: []gogui.View{
				gogui.Label(string(glyph), st),
			},
			OnClick: func(e gogui.EventCtx) {
				e.Consume()
				if a.o.NowPlaying.Command == nil {
					return
				}
				go func() {
					if err := a.o.NowPlaying.Command(action); err != nil {
						slog.Warn("now playing command", "err", err)
					}
				}()
			},
		})
	}

	progress := float32(0)
	if t.Duration > 0 && !math.IsNaN(t.Position) && !math.IsInf(t.Position, 0) {
		progress = float32(min(max(t.Position/t.Duration, 0), 1))
	}

	bar := gogui.DrawCanvas(gogui.DrawCanvasCfg{
		ID:      "now-playing-progress",
		Width:   width,
		Height:  5,
		Sizing:  gogui.FixedFixed,
		Version: uint64(progress * 10000),
		OnDraw: func(dc *gogui.DrawContext) {
			dc.FilledRoundedRect(
				0, 0, width, 5, 2.5,
				a.ui.Toolkit.Panel(gogui.ContainerCfg{}).Color,
			)
			if progress > 0 {
				dc.FilledRoundedRect(
					0, 0, width*progress, 5, 2.5,
					gogui.CurrentTheme().Cfg.ColorAccent,
				)
			}
		},
	})

	text := func(s string) gogui.View {
		return gogui.Label(
			widgets.Ellipsize(w, s, secondary, width),
			secondary,
		)
	}

	details := gogui.Column(gogui.ContainerCfg{
		Width:   width,
		Sizing:  gogui.FixedFit,
		Padding: gogui.NoPadding,
		Spacing: gogui.SpacingPx(5),
		Content: []gogui.View{
			gogui.Label(
				widgets.Ellipsize(w, t.Title, title, width),
				title,
			),
			text(t.Artist),
			text(t.Album),
			bar,
			text(nowPlayingTime(t.Position) + " / " +
				nowPlayingTime(t.Duration)),
			gogui.Row(gogui.ContainerCfg{
				Sizing:  gogui.FitFit,
				Padding: gogui.NoPadding,
				Content: []gogui.View{
					button("np-prev", 0xF04AE, "media_previous_track"),
					button("np-play", middle, "media_play_pause"),
					button("np-next", 0xF04AD, "media_next_track"),
				},
			}),
		},
	})

	return gogui.Row(a.ui.Toolkit.Panel(gogui.ContainerCfg{
		Sizing:  gogui.FillFill,
		Padding: gogui.PadAll(12),
		Spacing: gogui.SpacingPx(16),
		VAlign:  gogui.VAlignMiddle,
		Radius:  gogui.RadiusLarge,
		Content: []gogui.View{art, details},
	}))
}

func nowPlayingTime(seconds float64) string {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return "–:––"
	}
	s := int(seconds)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
