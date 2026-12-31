package weather

import (
	"math"
	"testing"
)

func TestAForecastInOtherUnitsIsConverted(t *testing.T) {
	v := func(f float64) *float64 { return &f }
	c := converter{from: Units{"°C", "km/h", "mm"}, to: Units{"°F", "mph", "in"}}
	h := c.hours([]Hour{{Temperature: v(20), Wind: v(16.0934), Rain: v(25.4)}})[0]
	for name, got := range map[string][2]float64{
		"temperature": {*h.Temperature, 68}, "wind": {*h.Wind, 10}, "rain": {*h.Rain, 1},
	} {
		if math.Abs(got[0]-got[1]) > 0.01 {
			t.Errorf("%s is %.3f, want %.0f", name, got[0], got[1])
		}
	}
	if h.Gust != nil || h.Feels != nil {
		t.Error("converting made up a detail the service left out")
	}
	if d := c.days([]Day{{High: v(0)}})[0]; *d.High != 32 || d.Low != nil {
		t.Errorf("a day converts to %v and %v", *d.High, d.Low)
	}
}

func TestUnitsThatMatchOrAreUnknownLeaveTheForecastAlone(t *testing.T) {
	twenty := 20.0
	in := []Hour{{Temperature: &twenty}}
	for _, c := range []converter{
		{}, {from: Units{Temperature: "°C"}},
		{from: Units{"°C", "km/h", "mm"}, to: Units{"°C", "km/h", "mm"}},
	} {
		if got := c.hours(in); *got[0].Temperature != 20 {
			t.Errorf("%+v changed 20 to %v", c, *got[0].Temperature)
		}
	}
}
