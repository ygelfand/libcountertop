package sendspin

import (
	"testing"

	"github.com/ygelfand/libcountertop/pkg/media/nowplaying"
)

func TestSendspinOffersStop(t *testing.T) {
	p := New(Dependencies{Settings: &memory{}})

	if !p.Now().Can.Has(nowplaying.CanStop) {
		t.Error("the player should offer stop, so the mini player can be closed")
	}
}

func TestStopClosesAPausedTrack(t *testing.T) {
	p := New(Dependencies{Settings: &memory{}})
	p.plays(track{Title: "Warm & Cold", Artist: "Mindr"})
	p.grouped("paused")

	p.Stop()

	if playing, paused := p.Playing(); playing || paused {
		t.Errorf("after stop: playing=%v paused=%v, want both false", playing, paused)
	}
}

func TestPlayingAgainAfterStopShowsTheTrack(t *testing.T) {
	p := New(Dependencies{Settings: &memory{}})
	p.plays(track{Title: "Warm & Cold", Artist: "Mindr"})
	p.grouped("paused")
	p.Stop()

	p.grouped("playing")
	p.grouped("paused")

	if _, paused := p.Playing(); !paused {
		t.Error("a group that played again after stop should read as paused once paused")
	}
}
