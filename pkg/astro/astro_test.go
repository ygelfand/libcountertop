package astro

import (
	"math"
	"testing"
	"time"
)

func TestSunriseAndSunset(t *testing.T) {
	for _, c := range []struct {
		name      string
		lat, lon  float64
		day       time.Time
		rise, set string
	}{
		{"greenwich equinox", 51.4769, 0, time.Date(2024, 3, 20, 0, 0, 0, 0, time.UTC), "06:03", "18:14"},
		{"greenwich midsummer", 51.4769, 0, time.Date(2024, 6, 20, 0, 0, 0, 0, time.UTC), "03:43", "20:21"},
		{"greenwich midwinter", 51.4769, 0, time.Date(2024, 12, 21, 0, 0, 0, 0, time.UTC), "08:03", "15:53"},
	} {
		got := Crossings(c.day, c.day.Add(24*time.Hour), c.lat, c.lon)
		if len(got) != 2 || !got[0].Rise || got[1].Rise {
			t.Fatalf("%s: %v, want a sunrise and a sunset", c.name, got)
		}
		for i, want := range []string{c.rise, c.set} {
			w, _ := time.Parse("15:04", want)
			at := c.day.Add(
				time.Duration(w.Hour())*time.Hour + time.Duration(w.Minute())*time.Minute,
			)
			if off := got[i].At.Sub(at).Abs(); off > 3*time.Minute {
				t.Errorf("%s: %v, want %s", c.name, got[i].At.Format("15:04:05"), want)
			}
		}
	}
}

func TestTheSunCanStayUpAllDay(t *testing.T) {
	day := time.Date(2024, 6, 20, 0, 0, 0, 0, time.UTC)
	if got := Crossings(day, day.Add(24*time.Hour), 69.65, 18.96); len(got) != 0 {
		t.Errorf("the sun crossed the horizon at %v above the Arctic Circle in June", got)
	}
	if Altitude(day, 69.65, 18.96) <= 0 {
		t.Error("the midnight sun is down")
	}
}

func TestTheMoonIsFullWhenItWas(t *testing.T) {
	for at, want := range map[time.Time]float64{
		time.Date(2024, 1, 25, 17, 54, 0, 0, time.UTC): 0.5,
		time.Date(2024, 4, 8, 18, 21, 0, 0, time.UTC):  0,
	} {
		off := math.Abs(Moon(at) - want)
		if off = math.Min(off, 1-off); off > 0.025 {
			t.Errorf("%v: %.3f through its cycle, want %.1f", at, Moon(at), want)
		}
	}
}
