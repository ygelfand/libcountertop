package youtube

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/subtitles"
)

func TestCaptionsListTheWantedLanguagesThenTheSpokenOneThenTheRest(t *testing.T) {
	var l captionList
	if err := json.Unmarshal([]byte(`{
		"captionTracks":[
			{"baseUrl":"a","languageCode":"ar","kind":"asr"},
			{"baseUrl":"b","languageCode":"en","kind":"asr"},
			{"baseUrl":"c","languageCode":"en","name":{"runs":[{"text":"English"}]}},
			{"baseUrl":"d","languageCode":"fr-CA","name":{"runs":[{"text":"French (Canada)"}]}},
			{"baseUrl":"e","languageCode":"fr","name":{"runs":[{"text":"French"}]}},
			{"baseUrl":"f","languageCode":"ko","name":{"runs":[{"text":"Korean"}]}},
			{"languageCode":"xx"}],
		"audioTracks":[{"defaultCaptionTrackIndex":0},{"defaultCaptionTrackIndex":5}],
		"defaultAudioTrackIndex":1}`), &l); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ wanted, want []string }{
		{[]string{"en", "en"}, []string{"c", "b", "f", "a", "d", "e"}},
		{[]string{"fr", "en"}, []string{"e", "d", "c", "b", "f", "a"}},
		{[]string{"de", "en"}, []string{"c", "b", "f", "a", "d", "e"}},
	} {
		var got []string
		for _, tr := range l.tracks(c.wanted...) {
			got = append(got, tr.URL)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("wanting %v: %v, want %v", c.wanted, got, c.want)
		}
	}
	names := subtitles.Names(l.tracks("en"), func(code string) string { return code })
	want := []string{
		"en",
		"en · auto-generated",
		"ko",
		"ar · auto-generated",
		"fr-CA · Canada",
		"fr",
	}
	if !slices.Equal(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
}

func TestCaptionsMoreThanTwoSecondsApartStayInOrder(t *testing.T) {
	cues, err := timedText([]byte(`{"events":[
		{"tStartMs":600000,"dDurationMs":1000,"segs":[{"utf8":"last"}]},
		{"tStartMs":0,"dDurationMs":1000,"segs":[{"utf8":"first"}]},
		{"tStartMs":3211,"dDurationMs":1000,"segs":[{"utf8":"second"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if cues[0].Text != "first" || cues[1].Text != "second" || cues[2].Text != "last" {
		t.Errorf("order %+v", cues)
	}
}

func TestGeneratedCaptionsScrollWithoutRepeating(t *testing.T) {
	cues, err := timedText([]byte(`{"events":[
		{"tStartMs":0,"dDurationMs":843279,"id":1},
		{"tStartMs":12559,"dDurationMs":4480,"segs":[{"utf8":"so"},{"utf8":" in","tOffsetMs":200}]},
		{"tStartMs":14350,"dDurationMs":2689,"aAppend":1,"segs":[{"utf8":"\n"}]},
		{"tStartMs":14360,"dDurationMs":5280,"segs":[{"utf8":"college"},{"utf8":" I"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[time.Duration]string{
		13 * time.Second: "so in", 15 * time.Second: "so in\ncollege I", 18 * time.Second: "college I",
	} {
		if got := subtitles.Showing(cues, at); got != want {
			t.Errorf("at %v: %q, want %q", at, got, want)
		}
	}
	if _, err := timedText([]byte(`{"events":[]}`)); err == nil {
		t.Error("a file with no captions gave no error")
	}
}

func TestThePlayerReplyCarriesItsCaptions(t *testing.T) {
	var w watched
	if err := json.Unmarshal(
		[]byte(`{"captions":{"playerCaptionsTracklistRenderer":{"captionTracks":[
		{"baseUrl":"https://example.com/a","languageCode":"en","kind":"asr"}]}}}`),
		&w,
	); err != nil {
		t.Fatal(err)
	}
	if got := infoOf("x", w).Captions; len(got) != 1 || got[0].Lang != "en" || got[0].Label == "" {
		t.Errorf("captions %+v", got)
	}
}
