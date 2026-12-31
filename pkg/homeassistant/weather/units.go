package weather

import (
	"strings"

	"github.com/ygelfand/libcountertop/pkg/homeassistant/states"
)

// Units are the ones Home Assistant gives a weather entity's numbers in.
type Units struct{ Temperature, Wind, Rain string }

func fahrenheit(unit string) bool { return strings.Contains(strings.ToUpper(unit), "F") }

func Celsius(v float64, unit string) float64 {
	if fahrenheit(unit) {
		return (v - 32) / 1.8
	}
	return v
}

func fromCelsius(v float64, unit string) float64 {
	if fahrenheit(unit) {
		return v*1.8 + 32
	}
	return v
}

var speeds = map[string]float64{
	"m/s": 1, "km/h": 1 / 3.6, "mph": 0.44704, "kn": 0.514444, "ft/s": 0.3048,
}

func MetersPerSecond(v float64, unit string) float64 {
	if per, ok := speeds[strings.ToLower(unit)]; ok {
		return v * per
	}
	return v
}

func Millimeters(v float64, unit string) float64 {
	if strings.HasPrefix(strings.ToLower(unit), "in") {
		return v * 25.4
	}
	return v
}

type converter struct{ from, to Units }

func (c converter) needed() bool {
	other := func(a, b string) bool { return a != "" && b != "" && a != b }
	return other(c.from.Temperature, c.to.Temperature) || other(c.from.Wind, c.to.Wind) ||
		other(c.from.Rain, c.to.Rain)
}

func converted(
	v *float64,
	from, to string,
	base func(float64, string) float64,
	back float64,
) *float64 {
	if v == nil || from == "" || to == "" || from == to {
		return v
	}
	out := base(*v, from) / back
	return &out
}

func (c converter) temperature(v *float64) *float64 {
	if v == nil || c.from.Temperature == "" || c.to.Temperature == "" {
		return v
	}
	out := fromCelsius(Celsius(*v, c.from.Temperature), c.to.Temperature)
	return &out
}

func (c converter) wind(v *float64) *float64 {
	return converted(v, c.from.Wind, c.to.Wind, MetersPerSecond, MetersPerSecond(1, c.to.Wind))
}

func (c converter) rain(v *float64) *float64 {
	return converted(v, c.from.Rain, c.to.Rain, Millimeters, Millimeters(1, c.to.Rain))
}

func (c converter) hours(in []Hour) []Hour {
	if !c.needed() {
		return in
	}
	out := make([]Hour, len(in))
	for i, h := range in {
		h.Temperature, h.Feels, h.Dew = c.temperature(
			h.Temperature,
		), c.temperature(
			h.Feels,
		), c.temperature(
			h.Dew,
		)
		h.Wind, h.Gust, h.Rain = c.wind(h.Wind), c.wind(h.Gust), c.rain(h.Rain)
		out[i] = h
	}
	return out
}

func (c converter) days(in []Day) []Day {
	if !c.needed() {
		return in
	}
	out := make([]Day, len(in))
	for i, d := range in {
		d.High, d.Low = c.temperature(d.High), c.temperature(d.Low)
		d.Rain, d.Wind = c.rain(d.Rain), c.wind(d.Wind)
		out[i] = d
	}
	return out
}

var unitAttributes = []string{attrUnit, attrWindUnit, attrRainUnit}

// unitsOf follows an entity's units, which someone can change at any time.
func (w *Weather) unitsOf(entity string) Units {
	if entity == "" {
		return Units{}
	}
	w.mu.Lock()
	followed, ok := w.units[entity]
	if !ok {
		followed = make(map[string]*states.Value, len(unitAttributes))
		for _, a := range unitAttributes {
			v := w.opts.States.Follow(entity, a)
			v.Changed.Listen(func(string) { w.opts.Redraw() })
			followed[a] = v
		}
		if w.units == nil {
			w.units = map[string]map[string]*states.Value{}
		}
		w.units[entity] = followed
	}
	w.mu.Unlock()
	text := func(a string) string {
		s, _ := followed[a].Get()
		return strings.TrimSpace(s)
	}
	return Units{Temperature: text(attrUnit), Wind: text(attrWindUnit), Rain: text(attrRainUnit)}
}

// Units are what every number here is in: the current weather's, or the forecast's without one.
func (w *Weather) Units() Units {
	entity := strings.TrimSpace(w.opts.Settings.Read().Entity)
	if entity == "" {
		entity = w.ForecastEntity()
	}
	return w.unitsOf(entity)
}

// toCurrent turns a forecast entity's numbers into the units of the entity current conditions come from.
func (w *Weather) toCurrent(entity string) converter {
	current := strings.TrimSpace(w.opts.Settings.Read().Entity)
	if current == "" || entity == current {
		return converter{}
	}
	return converter{from: w.unitsOf(entity), to: w.unitsOf(current)}
}
