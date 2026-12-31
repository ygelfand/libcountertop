package forecastview

import (
	"image"
	"math"
	"time"

	"github.com/ygelfand/libcountertop/pkg/astro"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/weather"
)

const (
	columns = 512
	rows    = 8
)

// Rows of the scene texture; the shaders read them by the same numbers.
const (
	rowSkyTop = iota
	rowSkyLow
	rowLine
	rowFall
	rowLanes
	rowMore
	rowTileSky
	rowTileRange
)

type rgb [3]float64

func hex(v uint32) rgb {
	return rgb{float64(v>>16) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255}
}

func mix(a, b rgb, t float64) rgb {
	for i := range a {
		a[i] += (b[i] - a[i]) * t
	}
	return a
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func ramp(v, lo, hi float64) float64 {
	t := clamp((v-lo)/(hi-lo), 0, 1)
	return t * t * (3 - 2*t)
}

var skies = []struct {
	altitude float64
	top, low rgb
}{
	{-32, hex(0x050817), hex(0x111a36)},
	{-17, hex(0x0e1536), hex(0x2c2e5c)},
	{-7, hex(0x21305f), hex(0x8f5a78)},
	{1, hex(0x36558f), hex(0xf0a06c)},
	{15, hex(0x3f7fc0), hex(0xe9d0ae)},
	{48, hex(0x2a70bd), hex(0xa5d2ee)},
}

func skyAt(altitude float64) (top, low rgb) {
	if altitude <= skies[0].altitude {
		return skies[0].top, skies[0].low
	}
	for i := 1; i < len(skies); i++ {
		if a, b := skies[i-1], skies[i]; altitude <= b.altitude {
			t := (altitude - a.altitude) / (b.altitude - a.altitude)
			return mix(a.top, b.top, t), mix(a.low, b.low, t)
		}
	}
	last := skies[len(skies)-1]
	return last.top, last.low
}

var heat = []struct {
	celsius float64
	color   rgb
}{
	{-18, hex(0x78a0ff)},
	{0, hex(0x82c8ff)},
	{10, hex(0x78dcc8)},
	{17, hex(0xbee182)},
	{24, hex(0xffc45c)},
	{35, hex(0xff6e46)},
}

func warmth(celsius float64) rgb {
	if celsius <= heat[0].celsius {
		return heat[0].color
	}
	for i := 1; i < len(heat); i++ {
		if a, b := heat[i-1], heat[i]; celsius <= b.celsius {
			return mix(a.color, b.color, (celsius-a.celsius)/(b.celsius-a.celsius))
		}
	}
	return heat[len(heat)-1].color
}

type falling struct{ cloud, rain, snow, thunder, fog float64 }

var conditions = map[string]falling{
	"clear-night":     {cloud: 0.05},
	"sunny":           {cloud: 0.05},
	"partlycloudy":    {cloud: 0.4},
	"cloudy":          {cloud: 0.9},
	"windy":           {cloud: 0.2},
	"windy-variant":   {cloud: 0.6},
	"fog":             {cloud: 0.6, fog: 1},
	"rainy":           {cloud: 0.9, rain: 0.45},
	"pouring":         {cloud: 1, rain: 1},
	"lightning":       {cloud: 0.95, thunder: 1},
	"lightning-rainy": {cloud: 1, rain: 0.8, thunder: 1},
	"snowy":           {cloud: 0.9, snow: 0.6},
	"snowy-rainy":     {cloud: 0.95, rain: 0.35, snow: 0.35},
	"hail":            {cloud: 0.95, rain: 0.7},
	"exceptional":     {cloud: 0.5},
}

const (
	broadDay  = 40.0
	coldestAt = 5
	warmestAt = 15
)

// fromDays stands in for an hourly forecast with each day's low and high.
func fromDays(now time.Time, days []weather.Day) []weather.Hour {
	var out []weather.Hour
	for _, d := range days {
		for _, p := range []struct {
			hour int
			temp *float64
		}{{coldestAt, d.Low}, {warmestAt, d.High}} {
			if p.temp == nil {
				continue
			}
			at := time.Date(
				d.Date.Year(),
				d.Date.Month(),
				d.Date.Day(),
				p.hour,
				0,
				0,
				0,
				now.Location(),
			)
			out = append(out, weather.Hour{At: at, Condition: d.Condition, Temperature: p.temp})
		}
	}
	return out
}

// forecast is what one page draws, whatever hours and days it covers.
type forecast struct {
	now      time.Time
	hours    []weather.Hour
	days     []weather.Day
	units    weather.Units
	lat, lon float64
	located  bool
	daily    bool

	// day marks a page for one whole day, and sure is how many of its hours the service forecasts.
	day  bool
	sure float64
}

func (f forecast) altitude(at time.Time) float64 {
	if f.daily {
		return broadDay
	}
	if f.located {
		return astro.Altitude(at, f.lat, f.lon)
	}
	h := float64(at.Hour()) + float64(at.Minute())/60
	return 45 * math.Sin(math.Pi*(h-6)/12)
}

// at reads one detail an hour offset from now, on a smooth curve through the hours around it.
func (f forecast) at(offset float64, detail func(weather.Hour) *float64) (float64, bool) {
	when := f.now.Add(time.Duration(offset * float64(time.Hour)))
	n := len(f.hours)
	if n == 0 {
		return 0, false
	}
	i := 0
	for i < n-1 && !f.hours[i+1].At.After(when) {
		i++
	}
	get := func(i int) *float64 { return detail(f.hours[min(max(i, 0), n-1)]) }
	a, b := get(i), get(i+1)
	switch {
	case a == nil && b == nil:
		return 0, false
	case a == nil:
		return *b, true
	case b == nil || i == n-1:
		return *a, true
	}
	t := clamp(when.Sub(f.hours[i].At).Hours()/f.hours[i+1].At.Sub(f.hours[i].At).Hours(), 0, 1)
	p, q := a, b
	if v := get(i - 1); v != nil {
		p = v
	}
	if v := get(i + 2); v != nil {
		q = v
	}
	v := 0.5 * (2**a + (*b-*p)*t + (2**p-5**a+4**b-*q)*t*t + (3**a-*p-3**b+*q)*t*t*t)
	return clamp(v, min(*a, *b, *p, *q), max(*a, *b, *p, *q)), true
}

func known(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

const (
	heavyRain = 4.0
	fastWind  = 14.0
	highUV    = 11.0
)

func (f forecast) falls(h weather.Hour) falling {
	c := conditions[h.Condition]
	if h.Cloud != nil {
		c.cloud = *h.Cloud / 100
	}
	if h.Rain == nil {
		return c
	}
	amount := math.Sqrt(clamp(weather.Millimeters(*h.Rain, f.units.Rain)/heavyRain, 0, 1))
	switch {
	case c.snow > 0 && c.rain > 0:
		c.snow, c.rain = amount*0.6, amount*0.6
	case c.snow > 0:
		c.snow = max(amount, 0.25)
	default:
		c.rain = amount
	}
	return c
}

func (f forecast) lane(k laneKind) func(weather.Hour) *float64 {
	amounts := false
	for _, h := range f.hours {
		amounts = amounts || h.Rain != nil
	}
	share := func(v *float64, of float64) *float64 {
		if v == nil {
			return nil
		}
		s := clamp(*v/of, 0, 1)
		return &s
	}
	return func(h weather.Hour) *float64 {
		switch k {
		case laneRain:
			if !amounts {
				return share(h.Chance, 100)
			}
			mm := weather.Millimeters(known(h.Rain), f.units.Rain)
			return share(&mm, 1.25*heavyRain)
		case laneWind:
			if h.Wind == nil {
				return nil
			}
			ms := weather.MetersPerSecond(*h.Wind, f.units.Wind)
			return share(&ms, fastWind)
		case laneHumidity:
			return share(h.Humidity, 100)
		}
		return share(h.UV, highUV)
	}
}

func (f forecast) gust(h weather.Hour) *float64 {
	if h.Gust == nil {
		return nil
	}
	s := clamp(weather.MetersPerSecond(*h.Gust, f.units.Wind)/fastWind, 0, 1)
	return &s
}

func temperature(h weather.Hour) *float64 { return h.Temperature }

// scene is a forecast laid out on one screen, with what stays the same from frame to frame.
type scene struct {
	forecast
	l                  layout
	low, high, highest float64
	peak               float64
	moonX              float32
	moonUp             bool
}

func compose(f forecast, l layout) *scene {
	s := &scene{forecast: f, l: l}
	s.highest, s.peak = f.highest(l)
	s.low, s.high = f.temperatures(l)
	s.moonX, s.moonUp = f.moonrise(l)
	return s
}

func (f forecast) temperatures(l layout) (low, high float64) {
	low, high = math.Inf(1), math.Inf(-1)
	for x := range columns {
		v, ok := f.at(float64(l.hours)*float64(x)/(columns-1), temperature)
		if ok {
			low, high = min(low, v), max(high, v)
		}
	}
	const least = 6
	if gap := least - (high - low); gap > 0 {
		low, high = low-gap/2, high+gap/2
	}
	return low, high
}

func (s *scene) lineAt(offset float64) float32 {
	v, _ := s.at(offset, temperature)
	return s.l.lineLow - (s.l.lineLow-s.l.lineTop)*float32((v-s.low)/(s.high-s.low))
}

// highest is how far up the sun gets on this page, and when.
func (f forecast) highest(l layout) (top, when float64) {
	top = 10.0
	for i := range 97 {
		offset := float64(l.hours) * float64(i) / 96
		if a := f.altitude(f.now.Add(time.Duration(offset * float64(time.Hour)))); a > top {
			top, when = a, offset
		}
	}
	return top, when
}

func arc(altitude, highest float64) float64 { return clamp(altitude/highest, 0, 1) }

type picture struct{ img *image.RGBA }

func (p picture) set(x, row int, v [4]float64) {
	o := p.img.PixOffset(x, row)
	for i, c := range v {
		p.img.Pix[o+i] = uint8(math.Round(255 * clamp(c, 0, 1)))
	}
}

func (s *scene) paint() *image.RGBA {
	f, l, low, high, highest := s.forecast, s.l, s.low, s.high, s.highest
	p := picture{image.NewRGBA(image.Rect(0, 0, columns, rows))}
	var lanes [4]func(weather.Hour) *float64
	for i := range l.lanes {
		lanes[i] = f.lane(l.lanes[i].kind)
	}
	fall := func(pick func(falling) float64) func(weather.Hour) *float64 {
		return func(h weather.Hour) *float64 { v := pick(f.falls(h)); return &v }
	}
	cloud := fall(func(c falling) float64 { return c.cloud })
	rain := fall(func(c falling) float64 { return c.rain })
	snow := fall(func(c falling) float64 { return c.snow })
	thunder := fall(func(c falling) float64 { return c.thunder })
	fog := fall(func(c falling) float64 { return c.fog })
	for x := range columns {
		offset := float64(l.hour((float32(x) + 0.5) / columns * l.w))
		alt := f.altitude(f.now.Add(time.Duration(offset * float64(time.Hour))))
		cover, _ := f.at(offset, cloud)
		top, bottom := skyAt(alt)
		gray := mix(hex(0x141926), hex(0x96a2b0), ramp(alt, -8, 20))
		top, bottom = mix(top, gray, 0.6*cover), mix(bottom, gray, 0.5*cover)
		stars := ramp(-alt, 9, 24) * (1 - cover)
		p.set(x, rowSkyTop, [4]float64{top[0], top[1], top[2], cover})
		p.set(x, rowSkyLow, [4]float64{bottom[0], bottom[1], bottom[2], stars})

		t, _ := f.at(offset, temperature)
		c := warmth(weather.Celsius(t, f.units.Temperature))
		p.set(x, rowLine, [4]float64{c[0], c[1], c[2], (t - low) / (high - low)})

		r, _ := f.at(offset, rain)
		white, _ := f.at(offset, snow)
		b, _ := f.at(offset, thunder)
		m, _ := f.at(offset, fog)
		p.set(x, rowFall, [4]float64{r, white, b, m})

		var v [4]float64
		for i, detail := range lanes {
			if detail != nil {
				v[i], _ = f.at(offset, detail)
			}
		}
		p.set(x, rowLanes, v)
		gust, _ := f.at(offset, f.gust)
		p.set(
			x,
			rowMore,
			[4]float64{gust, arc(alt, highest), ramp(alt, -0.8, 1.5), ramp(alt, -8, 20)},
		)
	}
	f.paintTiles(p, l)
	for x := range columns {
		offset := float64(l.hour((float32(x) + 0.5) / columns * l.w))
		guess := 0.0
		if f.day {
			guess = ramp(offset, f.sure-0.2, f.sure+0.8)
		}
		p.img.Pix[p.img.PixOffset(x, rowTileRange)+3] = uint8(math.Round(255 * guess))
	}
	return p.img
}

func (f forecast) paintTiles(p picture, l layout) {
	low, high := f.week(l.tiles)
	for x := range columns {
		at := (float32(x)+0.5)/columns*l.w - l.tileX
		if l.tiles == 0 || at < 0 {
			continue
		}
		i := min(int((at+l.tileGap/2)/(l.tileW+l.tileGap)), l.tiles-1)
		d := f.days[i]
		c := conditions[d.Condition]
		p.set(x, rowTileSky, [4]float64{c.cloud, c.rain, c.snow, c.thunder})
		if d.High != nil && d.Low != nil {
			a, b := (*d.Low-low)/(high-low), (*d.High-low)/(high-low)
			p.set(x, rowTileRange, [4]float64{a, b, 1, 0})
		}
	}
}

func (f forecast) week(n int) (low, high float64) {
	low, high = math.Inf(1), math.Inf(-1)
	for _, d := range f.days[:min(n, len(f.days))] {
		if d.Low != nil {
			low = min(low, *d.Low)
		}
		if d.High != nil {
			high = max(high, *d.High)
		}
	}
	if high <= low {
		return low, low + 1
	}
	return low, high
}
