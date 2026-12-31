package plex

import (
	"context"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/subtitles"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
)

var drawnFormats = []string{"srt", "subrip", "ass", "ssa", "vtt", "webvtt"}

const matroska = "mkv"

// drawn is whether this device draws the subtitle over a file that plays as is.
func (s Subtitle) drawn(container string) bool {
	return slices.Contains(drawnFormats, s.Codec) &&
		(s.Key != "" || strings.EqualFold(container, matroska))
}

func (it Item) subtitle() (Subtitle, bool) {
	if i := it.selected(); i >= 0 {
		return it.Subtitles[i], true
	}
	return Subtitle{}, false
}

func (it Item) selected() int {
	return slices.IndexFunc(it.Subtitles, func(s Subtitle) bool { return s.Selected })
}

func (it Item) container() string {
	if len(it.Media) == 0 {
		return ""
	}
	return it.Media[0].Container
}

// inside is a subtitle's place among those in the file itself, -1 for a separate file.
func (it Item) inside(i int) int {
	if i < 0 || it.Subtitles[i].Key != "" {
		return -1
	}
	n := 0
	for _, s := range it.Subtitles[:i] {
		if s.Key == "" {
			n++
		}
	}
	return n
}

func (it Item) tracks() []subtitles.Track {
	out := make([]subtitles.Track, len(it.Subtitles))
	for i, s := range it.Subtitles {
		out[i] = subtitles.Track{URL: "plex:" + s.ID, Lang: s.Lang, Name: s.Title}
	}
	return out
}

func (p *Player) caption(player *urlplayer.Player, now *playing) {
	c := player.Captions()
	c.Start("")
	c.Start(now.url)
	c.Give(now.url, nil)
	c.Offer(now.url, now.item.tracks())
	chosen := now.item.selected()
	if chosen < 0 {
		return
	}
	p.mu.Lock()
	now.chosen = chosen
	p.mu.Unlock()
	c.Choose(now.url, chosen)
}

func (p *Player) cues(ctx context.Context, t subtitles.Track) ([]subtitles.Cue, error) {
	p.mu.Lock()
	now := p.playing
	p.mu.Unlock()
	if now == nil || !now.direct {
		return nil, nil
	}
	i := slices.IndexFunc(
		now.item.Subtitles,
		func(s Subtitle) bool { return "plex:"+s.ID == t.URL },
	)
	if i < 0 {
		return nil, nil
	}
	s := now.item.Subtitles[i]
	if s.Key == "" || !s.drawn(now.item.container()) {
		return nil, nil
	}
	return subtitles.Read(ctx, now.lib.HTTP, subtitles.Track{
		URL:  now.lib.Base + s.Key + "?X-Plex-Token=" + url.QueryEscape(now.lib.Token),
		Lang: s.Lang,
	})
}

// subtitled keeps every line read from the file, so a track picked later has its lines.
func (p *Player) subtitled(address string, track int, c subtitles.Cue) {
	p.mu.Lock()
	now, player := p.playing, p.player
	if now == nil || now.url != address {
		p.mu.Unlock()
		return
	}
	if slices.Contains(now.heard[track], c) {
		p.mu.Unlock()
		return
	}
	now.heard[track] = append(now.heard[track], c)
	var show []subtitles.Cue
	if now.item.inside(now.chosen) == track {
		show = slices.Clone(now.heard[track])
	}
	p.mu.Unlock()
	if show != nil {
		player.Captions().Give(address, show)
	}
}

// recaptioned follows the viewer's choice: at once when drawn here, by starting again otherwise.
func (p *Player) recaptioned() {
	p.mu.Lock()
	now, player := p.playing, p.player
	p.mu.Unlock()
	if now == nil || player == nil {
		return
	}
	tracks, chosen, _ := player.Captions().State(now.url)
	if len(tracks) == 0 {
		return
	}
	p.mu.Lock()
	if p.playing != now || now.chosen == chosen {
		p.mu.Unlock()
		return
	}
	now.chosen = chosen
	picked := Subtitle{Part: now.item.Subtitles[0].Part}
	here := now.direct
	if chosen >= 0 {
		picked = now.item.Subtitles[chosen]
		here = here && picked.drawn(now.item.container())
	}
	show := []subtitles.Cue(nil)
	if here {
		show = slices.Clone(now.heard[now.item.inside(chosen)])
	}
	p.mu.Unlock()
	player.Captions().Give(now.url, show)
	safe.Go("plex subtitles", func() { p.pick(player, now, picked, here) })
}

func (p *Player) pick(player *urlplayer.Player, now *playing, s Subtitle, here bool) {
	ctx, cancel := context.WithTimeout(context.Background(), callTime)
	defer cancel()
	if err := now.lib.SetSubtitle(ctx, s.Part, s.ID); err != nil {
		slog.Warn("plex subtitles", "item", now.item.RatingKey, "err", err)
		return
	}
	p.mu.Lock()
	current := p.playing == now
	at := now.at
	p.mu.Unlock()
	if here || !current {
		return
	}
	if live := player.Elapsed(); live > 0 {
		at = live
	}
	if err := p.play(now.lib, now.item, at, !player.Paused()); err != nil {
		slog.Warn("plex subtitles", "item", now.item.RatingKey, "err", err)
		p.o.Output.Failed(err)
	}
}

// fresh is the item as the server has it now, with the subtitle it has selected.
func (l *Library) fresh(it Item) Item {
	ctx, cancel := context.WithTimeout(context.Background(), callTime)
	defer cancel()
	began := time.Now()
	got, err := l.Item(ctx, it.RatingKey)
	if err != nil || len(got.Media) == 0 {
		slog.Debug("plex item before playing", "item", it.RatingKey, "took", time.Since(began),
			"err", err)
		return it
	}
	return got
}
