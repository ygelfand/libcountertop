package plex

import (
	"context"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
)

func TestStoppingReportsWhereItWasAndReloadsTheTitle(t *testing.T) {
	a, f := rig(t)
	lib := &Library{ID: a.ID, HTTP: a.HTTP, Base: "http://near.example:32400", Token: "t"}
	it := Item{RatingKey: "42", Duration: 30 * time.Minute, Offset: 20 * time.Minute}
	s := New(Options{})
	s.library = lib
	now := time.Now()
	s.details["42"] = &shelf[Item]{items: []Item{it}, loaded: true, at: now}
	s.home = &shelf[Hub]{loaded: true, at: now}

	_, cancel := context.WithCancel(context.Background())
	s.player.player = urlplayer.New(urlplayer.Options{})
	s.player.playing = &playing{
		lib: lib, item: it, session: "s1", cancel: cancel, at: 3 * time.Minute,
	}
	s.player.stopReporting(Stopped)

	f.mu.Lock()
	got := f.reported
	f.mu.Unlock()
	if got.Get("state") != "stopped" || got.Get("time") != "180000" {
		t.Errorf("reported %v, want stopped at 180000", got)
	}
	if !s.details["42"].at.IsZero() || !s.home.at.IsZero() {
		t.Error("the title and the home rows kept the position from before playing")
	}
}
