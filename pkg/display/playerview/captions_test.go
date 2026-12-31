package playerview

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/shell"
	videoplayer "github.com/ygelfand/libcountertop/pkg/display/videopage"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/media/nowplaying"
	"github.com/ygelfand/libcountertop/pkg/media/subtitles"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type captioned struct {
	quiet
	captions *subtitles.Captions
}

func (captioned) Label() string         { return "" }
func (captioned) Kind() nowplaying.Kind { return nowplaying.FromApp }
func (captioned) Seek(time.Duration)    {}
func (captioned) CanSeek() bool         { return true }
func (captioned) Now() nowplaying.Now {
	return nowplaying.Now{Playing: true, Title: "Video", Can: basic}
}

func (c captioned) Captions() (subtitles.Playing, bool) {
	return subtitles.Playing{Captions: c.captions, Key: "video", At: time.Minute}, true
}

type captionScreen struct {
	t        *testing.T
	w        *gogui.Window
	pv       *Renderer
	page     *videoplayer.Page
	captions *subtitles.Captions
	drawn    *gogui.Layout
}

func newCaptionScreen(t *testing.T, tracks int) *captionScreen {
	t.Helper()
	presentation := widgets.NewUI(&screenSection{s: schema.DefaultScreen()})
	presentation.Reset()
	stack := shell.New()
	c := &subtitles.Captions{
		Read: func(_ context.Context, tr subtitles.Track) ([]subtitles.Cue, error) {
			return []subtitles.Cue{{End: time.Hour, Text: "caption " + tr.URL}}, nil
		},
	}
	offered := make([]subtitles.Track, tracks)
	for i := range offered {
		offered[i] = subtitles.Track{URL: strconv.Itoa(i), Lang: "en", Label: strconv.Itoa(i)}
	}
	c.Start("video")
	c.Offer("video", offered)
	s := &captionScreen{
		t: t, captions: c,
		w:    gogui.SimpleWindow("video", 1280, 800, &struct{}{}, func(*gogui.Window) {}),
		pv:   New(Dependencies{Shell: stack, UI: presentation, Loud: func() {}}),
		page: videoplayer.New(captioned{captions: c}, videoplayer.Dependencies{Shell: stack}),
	}
	s.page.Reveal()
	s.draw()
	return s
}

func (s *captionScreen) draw() {
	s.drawn = s.w.TestRender(func(w *gogui.Window) gogui.View { return s.pv.Video(w, s.page) })
}

func find(l *gogui.Layout, is func(*gogui.Shape) bool) *gogui.Shape {
	if l.Shape != nil && is(l.Shape) {
		return l.Shape
	}
	for i := range l.Children {
		if found := find(&l.Children[i], is); found != nil {
			return found
		}
	}
	return nil
}

func (s *captionScreen) named(id string) *gogui.Shape {
	return find(s.drawn, func(sh *gogui.Shape) bool {
		return sh.ID == id || strings.HasSuffix(sh.ID, ":"+id)
	})
}

func (s *captionScreen) says(text string) bool {
	return find(s.drawn, func(sh *gogui.Shape) bool {
		return sh.TC != nil && strings.Contains(sh.TC.Text, text)
	}) != nil
}

func (s *captionScreen) listed() bool { return s.named("captions-list") != nil }

func (s *captionScreen) picked(want int) bool {
	_, got, busy := s.captions.State("video")
	return got == want && !busy
}

// press taps a button and waits for what it should do; buttons act a moment after the tap.
func (s *captionScreen) press(id, what string, done func() bool) {
	s.t.Helper()
	ids := s.w.ResolveID(id)
	if len(ids) != 1 {
		s.t.Fatalf("%s is on screen as %q", id, ids)
	}
	if err := s.w.TestClick(ids[0]); err != nil {
		s.t.Fatal(err)
	}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		s.w.TestStep(time.Millisecond)
		s.draw()
		if done() {
			s.draw()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.t.Fatalf("pressing %s: %s never happened", id, what)
}

const ccButton = "video-6"

func TestCaptionsArePickedFromAListAndDrawn(t *testing.T) {
	s := newCaptionScreen(t, 22)
	if s.listed() {
		t.Fatal("the list is open before CC is pressed")
	}
	s.press(ccButton, "the list", s.listed)
	list, last := s.named("captions-list"), s.named("captions-22")
	if last == nil {
		t.Fatal("the list is missing tracks")
	}
	if list.Height > 800 || last.Y < list.Y+list.Height {
		t.Errorf("list %v high, last row at %v: nothing to scroll", list.Height, last.Y)
	}
	s.press("captions-1", "the first track", func() bool { return s.picked(0) })
	if s.listed() {
		t.Error("the list stayed open after a pick")
	}
	if !s.says("caption 0") {
		t.Error("the picked captions are not drawn")
	}
	s.press(ccButton, "the list", s.listed)
	s.press("captions-0", "captions off", func() bool { return s.picked(-1) })
	if s.says("caption 0") {
		t.Error("captions are still drawn after Off")
	}
}

func TestTheCaptionListClosesWithTheControls(t *testing.T) {
	s := newCaptionScreen(t, 3)
	s.press(ccButton, "the list", s.listed)
	s.page.Conceal()
	s.draw()
	if s.listed() {
		t.Error("the list outlived the controls")
	}
	s.page.Reveal()
	s.draw()
	if s.listed() {
		t.Error("the list came back with the controls")
	}
}

func TestASingleCaptionTrackIsOnOrOff(t *testing.T) {
	s := newCaptionScreen(t, 1)
	s.press(ccButton, "captions on", func() bool { return s.picked(0) })
	if s.listed() {
		t.Error("one track opened a list")
	}
	s.press(ccButton, "captions off", func() bool { return s.picked(-1) })
}
