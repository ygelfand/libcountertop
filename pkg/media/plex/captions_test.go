package plex

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/subtitles"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
)

type refusing struct{ playback.Output }

func (refusing) Failed(error) {}

const film = "http://near.example:32400/library/parts/1/file.mkv?X-Plex-Token=t"

func sub(id int, codec, title, language, key string) map[string]any {
	s := map[string]any{
		"id": id, "streamType": 3, "codec": codec, "displayTitle": title, "language": language,
		"languageTag": "en",
	}
	if key != "" {
		s["key"] = key
	}
	return s
}

func subbed(t *testing.T) (*Player, *fake, *Library, Item) {
	t.Helper()
	a, f := rig(t)
	f.streams = []map[string]any{
		sub(7, "pgs", "English (PGS)", "English", ""),
		sub(8, "srt", "English SDH (SRT)", "English", ""),
		sub(9, "srt", "English (SRT External)", "English", "/subs/9.srt"),
	}
	lib := &Library{ID: a.ID, HTTP: a.HTTP, Base: "http://near.example:32400", Token: "t"}
	it, err := lib.Item(t.Context(), "42")
	if err != nil {
		t.Fatal(err)
	}
	return NewPlayer(PlayerOptions{Output: refusing{}, HTTP: a.HTTP}), f, lib, it
}

func (f *fake) log() (asked, picked []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked), slices.Clone(f.picked)
}

func TestSubtitlesKnowWhoDrawsThem(t *testing.T) {
	_, _, _, it := subbed(t)
	if len(it.Subtitles) != 3 {
		t.Fatalf("subtitles %+v", it.Subtitles)
	}
	names := subtitles.Names(it.tracks(), func(string) string { return "Other" })
	want := []string{"English (PGS)", "English SDH (SRT)", "English (SRT External)"}
	if !slices.Equal(names, want) {
		t.Errorf("names %q, want Plex's own %q", names, want)
	}
	for i, c := range []struct {
		mkv, mp4 bool
		inside   int
	}{{false, false, 0}, {true, false, 1}, {true, true, -1}} {
		s := it.Subtitles[i]
		if s.drawn("mkv") != c.mkv || s.drawn("mp4") != c.mp4 || it.inside(i) != c.inside {
			t.Errorf("%s: drawn %v %v, inside %d, want %+v",
				s.Title, s.drawn("mkv"), s.drawn("mp4"), it.inside(i), c)
		}
	}
}

func TestAFileThatPlaysAsIsIsAskedForWithoutItsTextSubtitles(t *testing.T) {
	for _, c := range []struct {
		name   string
		picked int
		part   string
		direct bool
		asked  []string
	}{
		{"none picked", -1, "directplay", true, []string{"Generic none"}},
		{"text", 1, "directplay", true, []string{"Generic none"}},
		{"text, converted", 1, "transcode", false, []string{"Generic none", "burn"}},
		{"pictures", 0, "transcode", false, []string{"burn"}},
		{"none, converted", -1, "transcode", false, []string{"Generic none", ""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, f, lib, it := subbed(t)
			f.part = c.part
			if c.picked >= 0 {
				it.Subtitles[c.picked].Selected = true
			}
			s, err := lib.Stream(t.Context(), it, Decoder{Width: 1920, Height: 1088}, "s1")
			if err != nil || s.Direct != c.direct {
				t.Fatalf("stream %+v, %v", s, err)
			}
			if asked, _ := f.log(); !slices.Equal(asked, c.asked) {
				t.Errorf("asked %q, want %q", asked, c.asked)
			}
			if !c.direct && c.picked >= 0 && f.started.Get("subtitles") != "burn" {
				t.Errorf("the conversion was started with subtitles %q", f.started.Get("subtitles"))
			}
		})
	}
}

func TestPickingTextSwitchesInPlaceAndPicturesStartAgain(t *testing.T) {
	p, f, lib, it := subbed(t)
	_, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.player = urlplayer.New(urlplayer.Options{})
	c := p.player.Captions()
	c.Read, c.Changed = p.cues, p.recaptioned
	p.playing = &playing{
		lib: lib, item: it, session: "s1", cancel: cancel, url: film, direct: true, chosen: -1,
		heard: map[int][]subtitles.Cue{},
	}
	p.caption(p.player, p.playing)
	if _, picked := f.log(); len(picked) != 0 {
		t.Fatalf("starting changed the choice on the server: %q", picked)
	}
	says := func(want string) func() bool {
		return func() bool {
			text, _, _ := c.Line(film, 2*time.Second)
			return text == want
		}
	}
	line := func(text string) subtitles.Cue {
		return subtitles.Cue{Start: time.Second, End: 9 * time.Second, Text: text}
	}
	p.subtitled(film, 1, line("inside"))
	p.subtitled(film, 0, line("another track"))
	p.subtitled("http://old.example/", 1, line("another video"))
	if !says("")() {
		t.Error("a line shows with no subtitle picked")
	}

	c.Choose(film, 1)
	eventually(t, "the line from inside the video", says("inside"))
	p.subtitled(film, 1, subtitles.Cue{Start: time.Second, End: 9 * time.Second, Text: "more"})
	eventually(t, "a line heard after picking", says("inside\nmore"))
	c.Choose(film, 2)
	eventually(t, "the line from the separate file", says("from the file"))
	c.Choose(film, -1)
	eventually(t, "no line", says(""))
	eventually(t, "the choices on the server", func() bool {
		_, picked := f.log()
		return len(picked) == 3 && slices.Contains(picked, "8") && slices.Contains(picked, "9")
	})
	if asked, _ := f.log(); len(asked) != 0 {
		t.Fatalf("switching text started the video again: %q", asked)
	}

	f.mu.Lock()
	f.part = "none"
	f.mu.Unlock()
	c.Choose(film, 0)
	eventually(t, "a new start with the pictures burned in", func() bool {
		asked, _ := f.log()
		return slices.Equal(asked, []string{"burn"})
	})
}
