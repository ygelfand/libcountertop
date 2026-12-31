package forecastview

import (
	_ "embed"
	"image"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/ygelfand/libcountertop/pkg/astro"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/weather"
)

//go:embed common.glsl
var common string

//go:embed still.glsl
var still string

//go:embed live.glsl
var live string

// stillShader draws what only a new forecast changes, and how much of it covers the sky, in alpha.
func stillShader() string { return common + still }

// liveShader adds what moves over that drawing.
func liveShader() string { return common + live }

const grainSide = 256

// grain is tileable noise: two sizes of cloud in red and green, and two random values a pixel in blue and alpha.
var grain = sync.OnceValue(func() *image.RGBA {
	r := rand.New(rand.NewPCG(7, 21))
	octaves := func(base, count int) []float64 {
		out := make([]float64, grainSide*grainSide)
		gain, total := 1.0, 0.0
		for o := range count {
			n := base << o
			cells := make([]float64, n*n)
			for i := range cells {
				cells[i] = r.Float64()
			}
			for y := range grainSide {
				fy := float64(y) * float64(n) / grainSide
				y0 := int(fy)
				ty := ramp(fy-float64(y0), 0, 1)
				for x := range grainSide {
					fx := float64(x) * float64(n) / grainSide
					x0 := int(fx)
					tx := ramp(fx-float64(x0), 0, 1)
					at := func(i, j int) float64 { return cells[(y0+j)%n*n+(x0+i)%n] }
					a := at(0, 0) + (at(1, 0)-at(0, 0))*tx
					b := at(0, 1) + (at(1, 1)-at(0, 1))*tx
					out[y*grainSide+x] += gain * (a + (b-a)*ty)
				}
			}
			total += gain
			gain *= 0.55
		}
		for i := range out {
			out[i] = ramp(out[i]/total, 0.22, 0.78)
		}
		return out
	}
	big, small := octaves(4, 5), octaves(9, 4)
	p := picture{image.NewRGBA(image.Rect(0, 0, grainSide, grainSide))}
	for i := range big {
		p.set(i%grainSide, i/grainSide, [4]float64{big[i], small[i], r.Float64(), r.Float64()})
	}
	return p.img
})

// warmths is the week's temperature scale, coldest first.
func (s *scene) warmths() *image.RGBA {
	const wide = 64
	low, high := s.week(s.l.tiles)
	p := picture{image.NewRGBA(image.Rect(0, 0, wide, 1))}
	for x := range wide {
		c := warmth(weather.Celsius(low+(high-low)*float64(x)/(wide-1), s.units.Temperature))
		p.set(x, 0, [4]float64{c[0], c[1], c[2], 1})
	}
	return p.img
}

const calmDrift = 0.004

// values are the shader's numbers for one frame; the shaders read them by the same indexes.
func (s *scene) values(t time.Duration, picked float64, tile int) []float32 {
	f, l := s.forecast, s.l
	u := make([]float32, 43)
	sun := picked
	if f.day && picked < 0.02 {
		sun = s.peak
	}
	at := f.now.Add(time.Duration(sun * float64(time.Hour)))
	alt := f.altitude(at)
	copy(u, []float32{
		float32(t.Seconds()), l.x(float32(picked)), l.unit, l.lineTop, l.lineLow, l.skyTop, l.cloud,
		l.x0, float32(len(l.lanes)), l.axis, l.tileY, l.tileH, l.tileX, l.tileW, l.tileGap,
		float32(l.tiles),
	})
	u[16] = l.x(float32(sun))
	u[17] = l.lineLow - 6*l.unit + (l.skyTop-l.lineLow+6*l.unit)*float32(arc(alt, s.highest))
	u[18] = float32(ramp(alt, -3, 1))
	if s.moonUp {
		u[19], u[20], u[21] = s.moonX, l.skyTop+14*l.unit, 1
	}
	u[22] = float32(astro.Moon(f.now))
	wind, _ := f.at(0, func(h weather.Hour) *float64 { return h.Wind })
	ms := weather.MetersPerSecond(wind, f.units.Wind)
	u[23] = float32(clamp(ms/26, 0.04, 0.55))
	for i, lane := range l.lanes {
		u[24+2*i], u[25+2*i] = lane.base, max(lane.height, 1)
		u[32+i] = float32(lane.kind)
	}
	u[36] = float32(tile)
	u[37] = float32(clamp(alt/25, 0, 1))
	u[38] = float32(calmDrift + clamp(ms/fastWind, 0, 1)*0.02)
	u[39] = flash(t)
	const across = 22
	run := math.Mod(t.Seconds()/across, 1)*1.2 - 0.1
	u[40] = l.x0 + (l.x1-l.x0)*float32(run)
	u[41], u[42] = s.lineAt(picked), l.x1
	if s.vague() {
		u[1] = -l.w
	}
	return u
}

// flash is how bright the lightning is: two quick beats every few seconds.
func flash(t time.Duration) float32 {
	at := math.Mod(t.Seconds(), 5.3)
	beat := func(from, long float64) float64 {
		if at < from || at > from+long {
			return 0
		}
		return 1 - (at-from)/long
	}
	return float32(math.Max(beat(0.2, 0.16), beat(0.45, 0.4)))
}

// moonrise is the middle of the longest dark stretch on the page.
func (f forecast) moonrise(l layout) (float32, bool) {
	const steps = 96
	best, run, end := 0, 0, 0
	for i := range steps + 1 {
		at := f.now.Add(time.Duration(float64(l.hours) * float64(i) / steps * float64(time.Hour)))
		if f.altitude(at) > -5 {
			run = 0
			continue
		}
		if run++; run > best {
			best, end = run, i
		}
	}
	if best < 6 {
		return 0, false
	}
	mid := (float64(end) - float64(best)/2 + float64(best)*0.18) / steps
	return l.x(float32(math.Min(mid, 1)) * l.hours), true
}
