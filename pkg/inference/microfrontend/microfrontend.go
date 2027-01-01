// Package microfrontend turns 16-bit audio into the log mel features microWakeWord models read.
package microfrontend

import (
	"math"
	"slices"
)

const (
	fallingSmooth = 0.025
	risingSmooth  = 0.06
	leastSignal   = 0.05
	gainStrength  = 0.95
	gainOffset    = 80
	logScale      = 1 << 6
)

type Config struct {
	Rate         int
	WindowMs     int
	Channels     int
	Lower, Upper float64
}

type Frontend struct {
	hann    []float64
	placed  []int
	re, im  []float64
	stages  []twiddles
	filters []filter
	from    int
	energy  []float64
	mel     []float64
	noise   []float64
	out     []uint16
}

type twiddles struct{ re, im []float64 }

type filter struct {
	from    int
	weights []float64
}

func New(c Config) *Frontend {
	window := c.Rate * c.WindowMs / 1000
	n := 1
	for n < window {
		n <<= 1
	}
	f := &Frontend{
		hann:    hann(window),
		placed:  reversed(n)[:window],
		re:      make([]float64, n),
		im:      make([]float64, n),
		filters: melFilters(c, n),
		mel:     make([]float64, c.Channels),
		out:     make([]uint16, c.Channels),
	}
	for size := 4; size <= n; size <<= 1 {
		f.stages = append(f.stages, newTwiddles(size))
	}
	from, to := n, 0
	for _, m := range f.filters {
		if len(m.weights) > 0 {
			from, to = min(from, m.from), max(to, m.from+len(m.weights))
		}
	}
	f.from, f.energy = from, make([]float64, max(to-from, 0))
	return f
}

func (f *Frontend) Window() int { return len(f.hann) }

func (f *Frontend) Reset() { f.noise = nil }

// Process reads one window of samples; the result is reused by the next call.
func (f *Frontend) Process(samples []int16) []uint16 {
	f.spectrum(samples[:len(f.hann)])
	for i, m := range f.filters {
		sum := 0.0
		if len(m.weights) > 0 {
			energy := f.energy[m.from-f.from:][:len(m.weights)]
			for k, w := range m.weights {
				sum += energy[k] * w
			}
		}
		f.mel[i] = math.Sqrt(sum)
	}
	first := f.noise == nil
	if first {
		f.noise = slices.Clone(f.mel)
	}
	for i, e := range f.mel {
		if !first {
			smooth := fallingSmooth
			if e > f.noise[i] {
				smooth = risingSmooth
			}
			f.noise[i] = f.noise[i]*(1-smooth) + e*smooth
		}
		signal := max(e-f.noise[i], e*leastSignal)
		signal = signal / math.Pow(f.noise[i]+gainOffset, gainStrength) * gainOffset
		f.out[i] = uint16(min(math.Log(max(signal, 1))*logScale, math.MaxUint16))
	}
	return f.out
}

func (f *Frontend) spectrum(samples []int16) {
	re, im := f.re, f.im
	clear(re)
	clear(im)
	for i, s := range samples {
		re[f.placed[i]] = float64(s) * f.hann[i]
	}
	for i := 0; i+1 < len(re); i += 2 {
		re[i], re[i+1] = re[i]+re[i+1], re[i]-re[i+1]
	}
	last := len(f.stages) - 1
	for _, t := range f.stages[:last] {
		half := len(t.re)
		for at := 0; at < len(re); at += 2 * half {
			a, b := re[at:][:half], re[at+half:][:half]
			c, d := im[at:][:half], im[at+half:][:half]
			tr, ti := t.re[:half], t.im[:half]
			for k := range a {
				r := tr[k]*b[k] - ti[k]*d[k]
				i := tr[k]*d[k] + ti[k]*b[k]
				a[k], b[k] = a[k]+r, a[k]-r
				c[k], d[k] = c[k]+i, c[k]-i
			}
		}
	}

	// The last stage works out only the bins the mel filters read.
	t, half, bins := f.stages[last], len(re)/2, len(f.energy)
	a, b := re[f.from:][:bins], re[half+f.from:][:bins]
	c, d := im[f.from:][:bins], im[half+f.from:][:bins]
	tr, ti := t.re[f.from:][:bins], t.im[f.from:][:bins]
	for k := range f.energy {
		r := a[k] + (tr[k]*b[k] - ti[k]*d[k])
		i := c[k] + (tr[k]*d[k] + ti[k]*b[k])
		f.energy[k] = r*r + i*i
	}
}

func hann(n int) []float64 {
	w := make([]float64, n)
	for i := range w {
		w[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	return w
}

func reversed(n int) []int {
	out := make([]int, n)
	for i := 1; i < n; i++ {
		out[i] = out[i>>1] >> 1
		if i&1 == 1 {
			out[i] |= n >> 1
		}
	}
	return out
}

// newTwiddles steps round the circle by repeated multiplication, as zserge/microwakeword does.
func newTwiddles(size int) twiddles {
	half := size / 2
	t := twiddles{re: make([]float64, half), im: make([]float64, half)}
	stepIm, stepRe := math.Sincos(-2 * math.Pi / float64(size))
	re, im := 1.0, 0.0
	for k := range half {
		t.re[k], t.im[k] = re, im
		re, im = re*stepRe-im*stepIm, re*stepIm+im*stepRe
	}
	return t
}

func melFilters(c Config, n int) []filter {
	lower, upper := hzToMel(c.Lower), hzToMel(c.Upper)
	edge := make([]float64, c.Channels+2)
	for i := range edge {
		mel := lower + float64(i)*(upper-lower)/float64(c.Channels+1)
		edge[i] = melToHz(mel) * float64(n) / float64(c.Rate)
	}
	out := make([]filter, c.Channels)
	for ch := range out {
		left, center, right := edge[ch], edge[ch+1], edge[ch+2]
		for bin := 0; bin < n/2; bin++ {
			at := float64(bin)
			w := 0.0
			switch {
			case at > left && at <= center:
				w = (at - left) / (center - left)
			case at > center && at < right:
				w = (right - at) / (right - center)
			default:
				continue
			}
			if len(out[ch].weights) == 0 {
				out[ch].from = bin
			}
			out[ch].weights = append(out[ch].weights, w)
		}
	}
	return out
}

func hzToMel(hz float64) float64  { return 1127 * math.Log(1+hz/700) }
func melToHz(mel float64) float64 { return 700 * (math.Exp(mel/1127) - 1) }
