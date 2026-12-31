package forecastview

import (
	"math"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/homeassistant/weather"
)

var noon = time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)

func of(v float64) *float64 { return &v }

func hourly(n int, detail func(i int, h *weather.Hour)) []weather.Hour {
	out := make([]weather.Hour, n)
	for i := range out {
		out[i] = weather.Hour{
			At: noon.Add(
				time.Duration(i) * time.Hour,
			),
			Condition:   "sunny",
			Temperature: of(10 + float64(i%12)),
		}
		if detail != nil {
			detail(i, &out[i])
		}
	}
	return out
}

func week(n int) []weather.Day {
	out := make([]weather.Day, n)
	for i := range out {
		out[i] = weather.Day{
			Date:      time.Date(2026, 5, 20+i, 0, 0, 0, 0, time.UTC),
			Condition: "sunny", High: of(20 + float64(i)), Low: of(8),
		}
	}
	return out
}

func TestALayerIsThereOnlyWhenTheServiceGivesIt(t *testing.T) {
	if got := lanesIn(hourly(24, nil)); len(got) != 0 {
		t.Errorf("a bare forecast has layers %v", got)
	}
	got := lanesIn(hourly(24, func(i int, h *weather.Hour) {
		h.Chance = of(30)
		if i > 20 {
			h.UV = of(1)
		}
	}))
	if len(got) != 2 || got[0] != laneRain || got[1] != laneUV {
		t.Errorf("layers %v, want rain and UV", got)
	}
}

func TestEverythingFitsOnEveryScreen(t *testing.T) {
	all := []laneKind{laneRain, laneWind, laneHumidity, laneUV}
	for _, size := range [][2]int{{1280, 800}, {800, 1280}, {800, 480}, {960, 480}, {1024, 600}, {1920, 1200}} {
		for n := range len(all) + 1 {
			l := arrange(size[0], size[1], all[:n], 40, 7, 0)
			low := l.lineLow
			for i, lane := range l.lanes {
				if lane.height < 8*l.unit {
					t.Errorf("%v with %d layers: layer %d is %.0f tall", size, n, i, lane.height)
				}
				if top := lane.base - lane.height; top < low {
					t.Errorf(
						"%v with %d layers: layer %d starts at %.0f, over %.0f",
						size,
						n,
						i,
						top,
						low,
					)
				}
				low = lane.base
			}
			if low >= l.axis || l.axis >= l.tileY || l.tileY+l.tileH > l.h {
				t.Errorf(
					"%v with %d layers: layers end %.0f, hours %.0f, days %.0f to %.0f of %.0f",
					size,
					n,
					low,
					l.axis,
					l.tileY,
					l.tileY+l.tileH,
					l.h,
				)
			}
			if l.x0 != l.tileX || l.x1 != l.tileX+float32(l.tiles)*(l.tileW+l.tileGap)-l.tileGap {
				if math.Abs(float64(l.x1-(l.w-l.tileX))) > 0.5 {
					t.Errorf(
						"%v: the hours run %.0f to %.0f, the days from %.0f",
						size,
						l.x0,
						l.x1,
						l.tileX,
					)
				}
			}
			if right := l.tileX + float32(l.tiles)*(l.tileW+l.tileGap) - l.tileGap; right > l.w {
				t.Errorf("%v: the days end at %.0f of %.0f", size, right, l.w)
			}
		}
	}
}

func TestTheLineGoesThroughEachHour(t *testing.T) {
	f := forecast{now: noon, hours: hourly(26, nil)}
	for i, h := range f.hours[:24] {
		v, ok := f.at(float64(i), temperature)
		if !ok || math.Abs(v-*h.Temperature) > 0.01 {
			t.Errorf("hour %d reads %.2f, want %.0f", i, v, *h.Temperature)
		}
	}
	if v, _ := f.at(99, temperature); v != *f.hours[25].Temperature {
		t.Errorf("past the end reads %.1f, want the last hour", v)
	}
}

func TestADetailMissingFromSomeHoursIsNotZero(t *testing.T) {
	f := forecast{now: noon, hours: hourly(6, func(i int, h *weather.Hour) {
		if i == 3 {
			h.Wind = of(12)
		}
	})}
	if _, ok := f.at(0.5, func(h weather.Hour) *float64 { return h.Wind }); ok {
		t.Error("wind was made up for an hour without any")
	}
	if v, ok := f.at(2.5, func(h weather.Hour) *float64 { return h.Wind }); !ok || v != 12 {
		t.Errorf("wind next to a known hour is %v, %v", v, ok)
	}
}

func TestADayRunsFromMidnightToMidnight(t *testing.T) {
	f := forecast{now: noon, hours: hourly(45, nil), days: week(7)}
	for tile, sure := range map[int]float64{1: 24, 2: 8, 3: 0, 6: 0} {
		got, ok := f.on(tile)
		if !ok || got.now.Day() != 20+tile || got.now.Hour() != 0 {
			t.Fatalf("day %d starts at %v (%v)", tile, got.now, ok)
		}
		if min(got.sure, 24) != sure || got.vague() != (sure == 0) {
			t.Errorf("day %d has %.0f known hours, want %.0f", tile, got.sure, sure)
		}
		if end := got.hours[len(got.hours)-1].At.Sub(got.now).Hours(); end < 24 {
			t.Errorf("day %d is only drawn up to hour %.0f", tile, end)
		}
	}
	if _, ok := f.on(0); ok {
		t.Error("today opened as a day of its own")
	}
	if _, ok := f.on(-1); ok {
		t.Error("no day picked still opened one")
	}
}

func TestADayWithoutHoursGoesThroughItsLowAndHigh(t *testing.T) {
	f, _ := forecast{now: noon, hours: hourly(26, nil), days: week(7)}.on(4)
	for hour, want := range map[float64]float64{coldestAt: 8, warmestAt: 24} {
		if v, _ := f.at(hour, temperature); math.Abs(v-want) > 0.01 {
			t.Errorf("at %.0f:00 it is %.1f, want %.0f", hour, v, want)
		}
	}
}

func TestADayWithNeitherHoursNorTemperaturesDoesNotOpen(t *testing.T) {
	days := week(5)
	days[4].High, days[4].Low = nil, nil
	if _, ok := (forecast{now: noon, hours: hourly(26, nil), days: days}).on(4); ok {
		t.Error("an empty day opened")
	}
}

func TestTodayIsMarkedUntilADayIsPicked(t *testing.T) {
	f := forecast{now: noon, hours: hourly(40, nil), days: week(7)}
	l := arrange(1280, 800, nil, 24, 7, 0)
	if got := compose(f, l).marked(-1); got != 0 {
		t.Errorf("day %d is marked, want today", got)
	}
	day, _ := f.on(3)
	if got := compose(day, l).marked(3); got != 3 {
		t.Errorf("day %d is marked, want the picked one", got)
	}
	f.days = f.days[1:]
	if got := compose(f, l).marked(-1); got != -1 {
		t.Errorf("day %d is marked on a forecast that starts tomorrow", got)
	}
}

func TestATapFindsItsDay(t *testing.T) {
	l := arrange(1280, 800, nil, 24, 7, 0)
	for i := range 7 {
		x := l.tileX + float32(i)*(l.tileW+l.tileGap) + l.tileW/2
		if got := l.tileAt(x, l.tileY+5); got != i {
			t.Errorf("day %d reads as %d", i, got)
		}
	}
	if l.tileAt(l.tileX+l.tileW+l.tileGap/2, l.tileY+5) != -1 || l.tileAt(300, l.tileY-20) != -1 {
		t.Error("a tap between or above the days picked one")
	}
}

func TestDaysAloneStillMakeAPage(t *testing.T) {
	hours := fromDays(noon, week(5))
	if len(hours) != 10 || *hours[0].Temperature != 8 || *hours[1].Temperature != 20 {
		t.Fatalf("%d points from five days", len(hours))
	}
	f := forecast{now: hours[0].At, hours: hours, daily: true}
	s := compose(f, arrange(1280, 800, nil, 106, 0, 106))
	if s.lineAt(10) >= s.lineAt(0) {
		t.Error("the warm afternoon is drawn below the cold morning")
	}
	if s.moonUp || len(s.crossings()) != 0 {
		t.Error("a page of whole days has a night in it")
	}
}

func TestAFlatForecastStillDraws(t *testing.T) {
	f := forecast{
		now:   noon,
		hours: hourly(26, func(_ int, h *weather.Hour) { h.Temperature = of(5) }),
	}
	s := compose(f, arrange(800, 480, nil, 25, 0, 0))
	if y := s.lineAt(3); y <= s.l.lineTop || y >= s.l.lineLow {
		t.Errorf("a flat line sits at %.0f, outside %.0f to %.0f", y, s.l.lineTop, s.l.lineLow)
	}
	if got := s.paint().Bounds(); got.Dx() != columns || got.Dy() != rows {
		t.Errorf("painted %v", got)
	}
}

func TestRainInInchesIsAsWetAsInMillimeters(t *testing.T) {
	h := weather.Hour{Condition: "rainy", Rain: of(0.1)}
	in := forecast{units: weather.Units{Rain: "in"}}.falls(h)
	h.Rain = of(2.54)
	mm := forecast{units: weather.Units{Rain: "mm"}}.falls(h)
	if math.Abs(in.rain-mm.rain) > 0.001 || in.rain == 0 {
		t.Errorf("0.1 in falls as %.3f and 2.54 mm as %.3f", in.rain, mm.rain)
	}
}
