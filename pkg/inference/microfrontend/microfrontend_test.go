package microfrontend

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/zserge/microwakeword/audiofrontend"
)

var configs = map[string]Config{
	"microWakeWord": {Rate: 16000, WindowMs: 30, Channels: 40, Lower: 125, Upper: 7500},
	"gemini":        {Rate: 16000, WindowMs: 25, Channels: 40, Lower: 125, Upper: 7800},
}

func reference(c Config) *audiofrontend.Frontend {
	return audiofrontend.New(audiofrontend.Config{
		SampleRate:   c.Rate,
		WindowSizeMs: c.WindowMs,
		StepSizeMs:   10,
		NumChannels:  c.Channels,
		LowerFreq:    c.Lower,
		UpperFreq:    c.Upper,
	})
}

func sounds() map[string][]int16 {
	r := rand.New(rand.NewPCG(3, 4))
	made := func(at func(i int) float64) []int16 {
		out := make([]int16, 3*16000)
		for i := range out {
			out[i] = int16(max(math.MinInt16, min(math.MaxInt16, at(i))))
		}
		return out
	}
	return map[string][]int16{
		"silence": made(func(int) float64 { return 0 }),
		"hiss":    made(func(int) float64 { return 6 * (r.Float64() - 0.5) }),
		"noise":   made(func(int) float64 { return 60000 * (r.Float64() - 0.5) }),
		"square":  made(func(i int) float64 { return 40000 * float64(1-2*(i/37%2)) }),
		"sweep": made(func(i int) float64 {
			t := float64(i) / 16000
			return 20000 * math.Sin(7*t) * math.Sin(2*math.Pi*(200+1100*t)*t)
		}),
		"clicks after silence": made(func(i int) float64 {
			if i < 16000 || i%3000 != 0 {
				return 0
			}
			return 32000
		}),
	}
}

func TestFeaturesAreTheSameAsTheLibrarys(t *testing.T) {
	for name, c := range configs {
		f, want := New(c), reference(c)
		for sound, pcm := range sounds() {
			f.Reset()
			want.Reset()
			for at := 0; at+f.Window() <= len(pcm); at += 160 {
				window := pcm[at : at+f.Window()]
				ours, library := f.Process(window), want.ProcessFrame(window)
				if !slices.Equal(ours, library) {
					t.Fatalf("%s, %s at %d:\n got %v\nwant %v", name, sound, at, ours, library)
				}
			}
		}
	}
}

func BenchmarkFeatures(b *testing.B) {
	c := configs["microWakeWord"]
	pcm := sounds()["sweep"]
	b.Run("ours", func(b *testing.B) {
		f := New(c)
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			f.Process(pcm[i%200*160:])
		}
	})
	b.Run("library", func(b *testing.B) {
		f := reference(c)
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			f.ProcessFrame(pcm[i%200*160:])
		}
	})
}
