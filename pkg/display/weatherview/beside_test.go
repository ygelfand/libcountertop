package weatherview

import (
	"testing"

	"github.com/ygelfand/libcountertop/pkg/display/dashboard"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestWeatherBesideTheClockIsLevelWithIt(t *testing.T) {
	const vw, vh = 800, 1280
	clock := dashboard.Place(schema.PositionBottom, schema.AlignLeft, schema.SizeSmall, vw, vh)
	for at, x := range map[schema.Align]int{
		schema.AlignLeft:   0,
		schema.AlignCenter: (vw - clock.W) / 2,
		schema.AlignRight:  vw - clock.W,
	} {
		got := Beside(clock, at, vw)
		if got.Y != clock.Y || got.H != clock.H {
			t.Errorf("%s: %+v is not level with the clock's %+v", at, got, clock)
		}
		if got.X != x || got.W != clock.W {
			t.Errorf("%s: at %d and %d wide, want %d and %d", at, got.X, got.W, x, clock.W)
		}
	}
}
