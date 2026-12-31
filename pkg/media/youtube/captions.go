package youtube

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/subtitles"
	"github.com/ygelfand/libcountertop/pkg/say"
)

const (
	generated = "asr"
	ranks     = 4
)

type captionTrack struct {
	URL  string `json:"baseUrl"`
	Lang string `json:"languageCode"`
	Kind string `json:"kind"`
	Name struct {
		Runs []struct {
			Text string `json:"text"`
		} `json:"runs"`
	} `json:"name"`
}

func (t captionTrack) label() string {
	if t.Kind == generated {
		return say.T("subtitles.auto")
	}
	if len(t.Name.Runs) == 0 {
		return ""
	}
	_, region, _ := strings.Cut(t.Name.Runs[0].Text, "(")
	return strings.TrimSuffix(region, ")")
}

type captionList struct {
	Tracks []captionTrack `json:"captionTracks"`
	Audio  []struct {
		Usual *int `json:"defaultCaptionTrackIndex"`
	} `json:"audioTracks"`
	Playing int `json:"defaultAudioTrackIndex"`
}

// tracks puts the wanted languages first, then the one spoken in the video, then the rest.
func (l captionList) tracks(wanted ...string) []subtitles.Track {
	languages := append(wanted, l.spoken())
	rank := func(t captionTrack) int {
		place := slices.IndexFunc(languages, func(w string) bool {
			return w != "" && subtitles.Language(w) == subtitles.Language(t.Lang)
		})
		if place < 0 {
			return len(languages) * ranks
		}
		place *= ranks
		if !strings.EqualFold(t.Lang, languages[place/ranks]) {
			place++
		}
		if t.Kind == generated {
			place += 2
		}
		return place
	}
	list := slices.DeleteFunc(slices.Clone(l.Tracks), func(t captionTrack) bool {
		return t.URL == ""
	})
	slices.SortStableFunc(
		list,
		func(a, b captionTrack) int { return cmp.Compare(rank(a), rank(b)) },
	)
	out := make([]subtitles.Track, 0, len(list))
	for _, t := range list {
		out = append(out, subtitles.Track{URL: t.URL, Lang: t.Lang, Label: t.label()})
	}
	return out
}

func (l captionList) spoken() string {
	if l.Playing < 0 || l.Playing >= len(l.Audio) {
		return ""
	}
	if i := l.Audio[l.Playing].Usual; i != nil && *i >= 0 && *i < len(l.Tracks) {
		return l.Tracks[*i].Lang
	}
	return ""
}

func (r *Resolver) cues(ctx context.Context, t subtitles.Track) ([]subtitles.Cue, error) {
	u, err := url.Parse(t.URL)
	if err != nil {
		return nil, fmt.Errorf("youtube: captions: %w", err)
	}
	q := u.Query()
	q.Set("fmt", "json3")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("youtube: captions: %w", err)
	}
	ask(req)
	status, raw, err := send(r.http, req)
	if err != nil {
		return nil, fmt.Errorf("youtube: captions: %w", err)
	}
	if status/100 != 2 {
		return nil, fmt.Errorf("youtube: captions: %d", status)
	}
	return timedText(raw)
}

func timedText(raw []byte) ([]subtitles.Cue, error) {
	var body struct {
		Events []struct {
			Start int64 `json:"tStartMs"`
			Long  int64 `json:"dDurationMs"`
			Segs  []struct {
				Text string `json:"utf8"`
			} `json:"segs"`
		} `json:"events"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("youtube: captions: %w", err)
	}
	var cues []subtitles.Cue
	for _, e := range body.Events {
		var text strings.Builder
		for _, s := range e.Segs {
			text.WriteString(s.Text)
		}
		said := strings.TrimSpace(text.String())
		if said == "" || e.Long <= 0 {
			continue
		}
		start := time.Duration(e.Start) * time.Millisecond
		cues = append(cues, subtitles.Cue{
			Start: start, End: start + time.Duration(e.Long)*time.Millisecond, Text: said,
		})
	}
	if len(cues) == 0 {
		return nil, subtitles.ErrNoCues
	}
	slices.SortStableFunc(
		cues,
		func(a, b subtitles.Cue) int { return cmp.Compare(a.Start, b.Start) },
	)
	return cues, nil
}

func (p *Player) caption(s *source) {
	if s.live != nil {
		return
	}
	key := s.video.ID
	p.captions.Start(key)
	if offered, _, _ := p.captions.State(key); len(offered) == 0 {
		p.captions.Offer(key, s.info.Captions)
	}
}

func (p *Player) captionLanguage() []string {
	if lang := p.captions.Picked(); lang != "" {
		return []string{lang}
	}
	return nil
}

func (p *Player) recaptioned() {
	if s := p.current(); s != nil {
		p.o.Output.Changed(s)
	}
	p.changed()
}

func (s *source) Captions() (*subtitles.Captions, string) { return &s.p.captions, s.video.ID }
