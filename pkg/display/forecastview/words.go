package forecastview

import (
	"math"
	"strconv"
	"strings"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/weather"
	"github.com/ygelfand/libcountertop/pkg/say"
)

type side int

const (
	fromLeft side = iota
	centered
	fromRight
)

// pen writes on the page in its own units, with a soft shade that keeps words clear of the sky.
type pen struct {
	dc   *gogui.DrawContext
	unit float32
}

func (p pen) style(size float32, alpha uint8) gogui.TextStyle {
	st := gogui.CurrentTheme().Cfg.TextStyleDef
	st.Size, st.Color = size*p.unit, gogui.RGBA(0xff, 0xff, 0xff, alpha)
	return st
}

func (p pen) width(text string, size float32) float32 {
	return p.dc.TextWidth(text, p.style(size, 0xff))
}

// write puts text with its middle at y, and returns where it ends.
func (p pen) write(x, y float32, text string, size float32, st gogui.TextStyle, at side) float32 {
	st.Size = size * p.unit
	w := p.dc.TextWidth(text, st)
	switch at {
	case centered:
		x -= w / 2
	case fromRight:
		x -= w
	}
	top := y - p.dc.FontHeight(st)/2
	shade := st
	shade.Color = gogui.RGBA(0x04, 0x08, 0x18, 0x5c)
	d := max(1, 1.6*p.unit)
	p.dc.Text(x+d*0.4, top+d, text, shade)
	p.dc.Text(x-d*0.4, top+d*0.5, text, shade)
	p.dc.Text(x, top, text, st)
	return x + w
}

func (p pen) say(x, y float32, text string, size float32, alpha uint8, at side) float32 {
	return p.write(x, y, text, size, p.style(size, alpha), at)
}

func degrees(v float64) string { return strconv.Itoa(int(math.Round(v))) + "°" }

func number(v float64, places int) string {
	s := strconv.FormatFloat(v, 'f', places, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func (p *Page) hourName(t time.Time) string {
	if p.o.Clock24 != nil && p.o.Clock24() {
		return t.Format("15:04")
	}
	return say.ShortTime(t)
}

func (p *Page) minuteName(t time.Time) string {
	if p.o.Clock24 != nil && p.o.Clock24() {
		return t.Format("15:04")
	}
	return t.Format("3:04")
}

func weekday(t time.Time) string { return say.ShortDayName(t.Weekday()) }

func (p *Page) words(s *scene, picked float64, tile, vw, vh int) gogui.View {
	return gogui.DrawCanvas(gogui.DrawCanvasCfg{
		Width: float32(vw), Height: float32(vh), AlwaysRedraw: true,
		OnDraw: func(dc *gogui.DrawContext) {
			w := pen{dc: dc, unit: s.l.unit}
			p.headline(w, s, picked, tile)
			p.scale(w, s, picked)
			p.horizon(w, s)
			p.lanes(w, s, picked)
			p.tiles(w, s)
		},
	})
}

func (f forecast) conditionAt(at time.Time) string {
	shown := f.hours[0].Condition
	for _, h := range f.hours {
		if h.At.After(at) {
			break
		}
		shown = h.Condition
	}
	return shown
}

func (p *Page) headline(w pen, s *scene, picked float64, tile int) {
	at := s.now.Add(time.Duration(picked * float64(time.Hour)))
	temp, _ := s.at(picked, temperature)
	condition := s.conditionAt(at)
	feels, felt := s.at(picked, func(h weather.Hour) *float64 { return h.Feels })
	live := picked == 0 && !s.day && !s.daily
	if now, ok := p.o.Weather.Now(); ok && live {
		if now.Temperature != nil {
			temp = *now.Temperature
		}
		if now.Feels != nil {
			feels, felt = *now.Feels, true
		}
		condition = now.Condition
	}
	u := s.l.unit
	x := float32(gogui.PadLarge) + float32(widgets.CornerSide()) + 20*u
	middle := 82 * u
	if s.day && picked == 0 && tile >= 0 && tile < len(s.days) {
		p.dayHeadline(w, s, x, s.days[tile])
		return
	}
	end := w.say(x, middle, degrees(temp), 112, 0xff, fromLeft) + 18*u
	lines := []string{say.T("weather.cond." + condition)}
	switch {
	case s.daily:
		lines = append(lines, weekday(at))
	case !live:
		when := p.hourName(at)
		if s.day || at.Day() != time.Now().Day() {
			when = weekday(at) + " " + p.hourName(at)
		}
		lines = append(lines, when)
	}
	if felt {
		lines = append(lines, say.F("weather.feels", map[string]any{"T": degrees(feels)}))
	}
	var next []string
	if live {
		next = p.next(s)
	}
	if s.l.portrait {
		lines, next = append(lines, next...), nil
	}
	w.beside(end, middle, lines, next)
}

// beside stacks lines next to the big number, and more of them in a second column.
func (p pen) beside(x, middle float32, lines, more []string) {
	u := p.unit
	gap := float32(34)
	if len(lines) > 3 {
		gap = 30
	}
	y := middle - gap*u*float32(len(lines)-1)/2
	right := x
	for i, line := range lines {
		size, alpha := float32(25), uint8(0xdc)
		if i == 0 {
			size, alpha = 33, 0xff
		}
		right = max(right, p.say(x, y+gap*u*float32(i), line, size, alpha, fromLeft))
	}
	for i, line := range more {
		p.say(right+48*u, middle+34*u*(float32(i)-float32(len(more)-1)/2), line, 25, 0xf0, fromLeft)
	}
}

// dayHeadline sums a day up; what its layers cannot show by the hour is said in words.
func (p *Page) dayHeadline(w pen, s *scene, x float32, d weather.Day) {
	middle := 82 * s.l.unit
	big := d.High
	if big == nil {
		v, _ := s.at(s.peak, temperature)
		big = &v
	}
	end := w.say(x, middle, degrees(*big), 112, 0xff, fromLeft) + 18*s.l.unit
	name := say.DayName(d.Date.Weekday())
	lines := []string{say.T("weather.cond." + d.Condition), name}
	if d.Low != nil {
		lines = append(lines, say.F("weather.low", map[string]any{"T": degrees(*d.Low)}))
	}
	var more []string
	if s.vague() {
		more = p.figures(s, d)
	}
	if s.l.portrait {
		lines, more = append(lines, more...), nil
	}
	w.beside(end, middle, lines, more)
}

func (p *Page) figures(s *scene, d weather.Day) []string {
	var out []string
	if rain := s.rain(d.Rain, d.Chance); rain != "" {
		out = append(out, say.T("weather.lane.rain")+" "+rain)
	}
	if d.Wind != nil {
		out = append(
			out,
			say.T("weather.lane.wind")+" "+strings.TrimSpace(number(*d.Wind, 0)+" "+s.units.Wind),
		)
	}
	if d.UV != nil {
		out = append(out, say.T("weather.lane.uv")+" "+number(*d.UV, 0))
	}
	return out
}

// rain is an amount, a chance, or both.
func (f forecast) rain(amount, chance *float64) string {
	var out []string
	if amount != nil {
		places := 1
		if strings.HasPrefix(f.units.Rain, "in") {
			places = 2
		}
		out = append(out, strings.TrimSpace(number(*amount, places)+" "+f.units.Rain))
	}
	if chance != nil {
		out = append(out, number(*chance, 0)+"%")
	}
	return strings.Join(out, ", ")
}

// next says when rain or snow starts and stops.
func (p *Page) next(s *scene) []string {
	wet := func(h weather.Hour) string {
		switch c := s.falls(h); {
		case c.snow > 0.2:
			return "snow"
		case c.rain > 0.2:
			return "rain"
		}
		return ""
	}
	var out []string
	falling := wet(s.hours[0])
	for _, h := range s.hours[1:] {
		if h.At.Sub(s.now).Hours() > float64(s.l.hours) {
			break
		}
		kind := wet(h)
		when := map[string]any{"T": p.hourName(h.At)}
		switch {
		case falling == "" && kind != "":
			out = append(out, say.F("weather.next."+kind, when))
		case falling != "" && kind == "":
			return append(out, say.F("weather.next.dry", when))
		}
		falling = kind
	}
	return out
}

const scaleHours = 3

func (p *Page) scale(w pen, s *scene, picked float64) {
	u := s.l.unit
	if s.daily {
		for _, h := range s.hours {
			at := h.At.Sub(s.now).Hours()
			x := min(max(s.l.x(float32(at)), s.l.x0+24*u), s.l.w-30*u)
			w.say(x, s.lineAt(at)+30*u, degrees(*h.Temperature), 23, 0xeb, centered)
			if h.At.Hour() == warmestAt {
				w.say(x, s.l.axis, weekday(h.At), 21, 0xc0, centered)
			}
		}
		return
	}
	if s.day {
		for _, h := range s.hours {
			at := h.At.Sub(s.now).Hours()
			if at > s.sure && at > 0 && at < float64(s.l.hours) {
				w.say(
					s.l.x(float32(at)),
					s.lineAt(at)+30*u,
					degrees(*h.Temperature),
					23,
					0xeb,
					centered,
				)
			}
		}
	}
	mark := s.now.Truncate(time.Hour)
	for ; mark.Hour()%scaleHours != 0 || !mark.After(s.now); mark = mark.Add(time.Hour) {
	}
	for ; ; mark = mark.Add(scaleHours * time.Hour) {
		at := mark.Sub(s.now).Hours()
		if at > float64(s.l.hours) || s.l.x(float32(at)) > s.l.w-34*u {
			break
		}
		x := s.l.x(float32(at))
		if x < s.l.x0+62*u {
			continue
		}
		if t, _ := s.at(at, temperature); !s.day || at <= s.sure {
			w.say(x, s.lineAt(at)+30*u, degrees(t), 23, 0xeb, centered)
		}
		if math.Abs(at-picked) > 0.9 {
			w.say(x, s.l.axis, p.hourName(mark), 19, 0x9e, centered)
		}
	}
	at := s.now.Add(time.Duration(picked * float64(time.Hour)))
	label := p.minuteName(at)
	switch {
	case picked == 0 && s.day:
		label = p.hourName(at)
	case picked == 0:
		label = say.T("weather.now")
	}
	x := min(max(s.l.x(float32(picked)), 34*u), s.l.w-40*u)
	w.say(x, s.l.axis, label, 20, 0xff, centered)
}

func (p *Page) horizon(w pen, s *scene) {
	u := s.l.unit
	for _, c := range s.crossings() {
		word := "weather.sunset"
		if c.Rise {
			word = "weather.sunrise"
		}
		text := say.F(word, map[string]any{"T": p.minuteName(c.At)})
		half := w.width(text, 20)/2 + 8*u
		at := c.At.Sub(s.now).Hours()
		x := s.l.x(float32(at))
		if x < s.l.x0+half || x > s.l.w-half {
			continue
		}
		reach := float64(half / (s.l.x1 - s.l.x0) * s.l.hours)
		y := min(s.lineAt(at), s.lineAt(at-reach), s.lineAt(at+reach)) - 22*u
		w.say(x, y, text, 20, 0xe6, centered)
	}
}

func (p *Page) lanes(w pen, s *scene, picked float64) {
	u := s.l.unit
	for _, lane := range s.l.lanes {
		title, color := "", gogui.Color{}
		var value []string
		read := func(detail func(weather.Hour) *float64) (float64, bool) { return s.at(picked, detail) }
		switch lane.kind {
		case laneRain:
			title, color = "weather.lane.rain", gogui.RGB(0xa6, 0xcb, 0xfd)
			var amount, chance *float64
			if v, ok := read(func(h weather.Hour) *float64 { return h.Rain }); ok {
				amount = &v
			}
			if v, ok := read(func(h weather.Hour) *float64 { return h.Chance }); ok {
				chance = &v
			}
			value = append(value, s.rain(amount, chance))
		case laneWind:
			title, color = "weather.lane.wind", gogui.RGB(0xb4, 0xe6, 0xdf)
			if v, ok := read(func(h weather.Hour) *float64 { return h.Wind }); ok {
				value = append(value, strings.TrimSpace(number(v, 0)+" "+s.units.Wind))
			}
			if v, ok := read(func(h weather.Hour) *float64 { return h.Gust }); ok {
				value = append(value, say.F("weather.gusts", map[string]any{"N": number(v, 0)}))
			}
		case laneHumidity:
			title, color = "weather.lane.humidity", gogui.RGB(0xc5, 0xbf, 0xf6)
			if v, ok := read(func(h weather.Hour) *float64 { return h.Humidity }); ok {
				value = append(value, number(v, 0)+"%")
			}
			if v, ok := read(func(h weather.Hour) *float64 { return h.Dew }); ok {
				value = append(value, say.F("weather.dew", map[string]any{"T": degrees(v)}))
			}
		case laneUV:
			title, color = "weather.lane.uv", gogui.RGB(0xfd, 0xda, 0x96)
			if v, ok := read(func(h weather.Hour) *float64 { return h.UV }); ok {
				value = append(value, number(v, 0))
			}
		}
		y := lane.base - lane.height - 14*u
		st := w.style(21, 0xff)
		st.Color = color
		end := w.write(s.l.x0+16*u, y, say.T(title), 21, st, fromLeft)
		end = w.say(end+12*u, y, strings.Join(value, ", "), 21, 0xdc, fromLeft)
		if lane.kind == laneWind {
			p.arrows(w, s, lane, end)
		}
	}
}

// arrows point the way the wind blows; a bearing is where it comes from.
func (p *Page) arrows(w pen, s *scene, lane lane, clear float32) {
	u := s.l.unit
	color := gogui.RGBA(0xd8, 0xf2, 0xee, 0xe6)
	for at := 1.5; at < float64(s.l.hours); at += scaleHours {
		x := s.l.x(float32(at))
		when := s.now.Add(time.Duration(at * float64(time.Hour)))
		from := bearingAt(s.hours, when)
		tall := lane.height
		share, ok := s.at(at, s.gust)
		if !ok {
			share, _ = s.at(at, s.lane(laneWind))
		}
		y := lane.base - tall*float32(share) - 14*u
		if from == nil || s.day && at > s.sure || x > s.l.w-20*u ||
			x < clear+20*u && y < lane.base-tall+4*u {
			continue
		}
		a := (*from + 180) * math.Pi / 180
		dx, dy := float32(math.Sin(a)), float32(-math.Cos(a))
		const long, wing = 8, 5
		tipX, tipY := x+dx*long*u, y+dy*long*u
		w.dc.Line(x-dx*long*u, y-dy*long*u, tipX, tipY, color, 2.4*u)
		for _, turn := range []float32{-1, 1} {
			w.dc.Line(tipX, tipY,
				tipX-(dx+dy*turn)*wing*u, tipY-(dy-dx*turn)*wing*u, color, 2.4*u)
		}
	}
}

func bearingAt(hours []weather.Hour, at time.Time) *float64 {
	var from *float64
	for _, h := range hours {
		if h.At.After(at) {
			break
		}
		from = h.Bearing
	}
	return from
}

func (p *Page) tiles(w pen, s *scene) {
	l, u := s.l, s.l.unit
	today := time.Now()
	for i, d := range s.days[:min(l.tiles, len(s.days))] {
		x := l.tileX + float32(i)*(l.tileW+l.tileGap)
		name := weekday(d.Date)
		if d.Date.YearDay() == today.YearDay() && d.Date.Year() == today.Year() {
			name = say.T("weather.today")
		}
		size := float32(20)
		if room := l.tileW - 58*u; w.width(name, size) > room {
			size *= room / w.width(name, size)
		}
		w.say(x+12*u, l.tileY+22*u, name, size, 0xff, fromLeft)
		y := l.tileY + l.tileH - 34*u
		if d.High != nil {
			w.say(x+12*u, y, degrees(*d.High), 23, 0xff, fromLeft)
		}
		if d.Low != nil {
			w.say(x+l.tileW-12*u, y, degrees(*d.Low), 21, 0xc4, fromRight)
		}
	}
}
