package forecastview

import "github.com/ygelfand/libcountertop/pkg/homeassistant/weather"

type laneKind int

const (
	laneRain laneKind = iota
	laneWind
	laneHumidity
	laneUV
)

type lane struct {
	kind         laneKind
	base, height float32
}

const (
	tilesMost = 7

	landscapeHours = 24
	portraitHours  = 18
)

// layout places the page's parts in panel pixels.
type layout struct {
	w, h, unit       float32
	portrait         bool
	x0, x1           float32
	hours            float32
	lineTop, lineLow float32
	skyTop, cloud    float32
	lanes            []lane
	axis             float32
	tileY, tileH     float32
	tileX, tileW     float32
	tileGap          float32
	tiles            int
}

// arrange lays the page out; span is how many hours it covers, or 0 for as many as suit the screen.
func arrange(w, h int, kinds []laneKind, hours float32, tiles int, span float32) layout {
	l := layout{w: float32(w), h: float32(h), portrait: h > w, tiles: min(tiles, tilesMost)}
	l.unit = min(l.w, l.h) / 800
	l.hours = landscapeHours
	tileH := float32(90)
	pad := 20 * l.unit
	l.x0, l.x1 = pad, l.w-pad
	l.skyTop, l.cloud = 0.13*l.h, 0.235*l.h
	l.lineTop, l.lineLow = 0.335*l.h, 0.475*l.h
	if l.portrait {
		l.hours, tileH = portraitHours, 174
		l.skyTop, l.cloud = 0.10*l.h, 0.205*l.h
		l.lineTop, l.lineLow = 0.30*l.h, 0.44*l.h
	}
	if len(kinds) == 0 {
		l.lineTop, l.lineLow = 0.40*l.h, 0.66*l.h
		tileH = max(tileH, 160)
	}
	if span > 0 {
		l.hours = span
	}
	l.hours = min(l.hours, max(hours, 1))
	l.tileH = tileH * l.unit
	l.tileY = l.h - l.tileH - 12*l.unit
	if l.tiles == 0 {
		l.tileY, l.tileH = l.h, 0
	} else {
		l.tileX, l.tileGap = pad, 10*l.unit
		l.tileW = (l.w - 2*pad - l.tileGap*float32(l.tiles-1)) / float32(l.tiles)
	}
	l.axis = l.tileY - 18*l.unit
	if n := float32(len(kinds)); n > 0 {
		from, to := l.lineLow+50*l.unit, l.axis-28*l.unit
		pitch := min((to-from)/n, 118*l.unit)
		for i, k := range kinds {
			l.lanes = append(l.lanes, lane{
				kind:   k,
				base:   from + pitch*float32(i+1),
				height: pitch - 36*l.unit,
			})
		}
	}
	return l
}

func (l layout) x(hour float32) float32 { return l.x0 + (l.x1-l.x0)*hour/l.hours }

func (l layout) hour(x float32) float32 {
	return min(max((x-l.x0)/(l.x1-l.x0)*l.hours, 0), l.hours)
}

func lanesIn(hours []weather.Hour) []laneKind {
	var out []laneKind
	for _, k := range []struct {
		kind laneKind
		has  func(weather.Hour) bool
	}{
		{laneRain, func(h weather.Hour) bool { return h.Rain != nil || h.Chance != nil }},
		{laneWind, func(h weather.Hour) bool { return h.Wind != nil }},
		{laneHumidity, func(h weather.Hour) bool { return h.Humidity != nil }},
		{laneUV, func(h weather.Hour) bool { return h.UV != nil }},
	} {
		for _, h := range hours {
			if k.has(h) {
				out = append(out, k.kind)
				break
			}
		}
	}
	return out
}

// tileAt is the day under a point, or -1.
func (l layout) tileAt(x, y float32) int {
	if l.tiles == 0 || y < l.tileY || y > l.tileY+l.tileH || x < l.tileX {
		return -1
	}
	i := int((x - l.tileX) / (l.tileW + l.tileGap))
	if i >= l.tiles || x > l.tileX+float32(i)*(l.tileW+l.tileGap)+l.tileW {
		return -1
	}
	return i
}
