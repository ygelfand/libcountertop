package radarview

import (
	"testing"
	"testing/synctest"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/radar"
)

func TestPicturesAreDroppedOnceTheRadarIsLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := New(Options{Radar: radar.New(radar.Options{})})
		for _, key := range []string{"radar/test", "radar-back/test"} {
			gogui.UseImage(key, 1, 1, make([]uint8, 4))
		}
		r.keep("slot", "radar/test")
		r.back = backdrop{m: radar.Map{Frames: make([]radar.Frame, 3)}, key: "radar-back/test"}

		r.awake()
		time.Sleep(idle - time.Second)
		r.awake()
		time.Sleep(idle - time.Second)
		synctest.Wait()
		if !gogui.HasImage("radar/test") || !gogui.HasImage("radar-back/test") {
			t.Fatal("a picture went while the radar was in use")
		}

		time.Sleep(2 * time.Second)
		synctest.Wait()
		if gogui.HasImage("radar/test") || gogui.HasImage("radar-back/test") {
			t.Error("a picture stayed after the radar was left")
		}
		if r.back.m.Frames != nil {
			t.Error("the backdrop still holds its map's frames")
		}
	})
}
