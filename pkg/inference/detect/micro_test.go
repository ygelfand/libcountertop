package detect

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/zserge/microwakeword"
	"github.com/zserge/microwakeword/audiofrontend"

	"github.com/ygelfand/libcountertop/pkg/inference/wake"
	assets "github.com/ygelfand/libcountertop/pkg/inference/wakeassets"
)

const micFrame = 320

func sweep(seconds int) []int16 {
	r := rand.New(rand.NewPCG(1, 2))
	out := make([]int16, seconds*16000)
	phase := 0.0
	for i := range out {
		t := float64(i) / 16000
		phase += 2 * math.Pi * (300 + 1200*math.Abs(math.Sin(2*t))) / 16000
		loud := 9000 * math.Max(0, math.Sin(7*t))
		out[i] = int16(loud*math.Sin(phase) + 400*(r.Float64()-0.5))
	}
	return out
}

func stopModel(t *testing.T, step int) wake.Model {
	t.Helper()
	path, err := assets.Stop(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := wake.Model{ID: "stop", Kind: wake.KindMicroWakeWord, Path: path}
	m.Config.ModelPath = path
	m.Config.SlidingWindowSize = assets.StopWindowSize
	m.Config.FeaturesStepMs = step
	return m
}

func TestSharedFeaturesAreTheLibrarysOwn(t *testing.T) {
	audio := sweep(2)
	for _, step := range []int{10, 20} {
		want := audiofrontend.New(audiofrontend.DefaultConfig(step)).ProcessAllInt8(audio)
		for _, size := range []int{micFrame, 77, 4000} {
			f := newMicroFeatures(step)
			var got [][]int8
			for part := range slices.Chunk(audio, size) {
				got = append(got, f.of(part)...)
			}
			if !slices.EqualFunc(got, want, slices.Equal[[]int8]) {
				t.Errorf("%d ms step, %d samples at a time: %d rows, want %d the same",
					step, size, len(got), len(want))
			}
		}
	}
}

func TestEveryModelScoresAsItWouldAlone(t *testing.T) {
	b := newMicroBackend()
	alone := map[string]*microwakeword.Detector{}
	for key, step := range map[string]int{"a": 10, "b": 10, "slow": 20, "unset": 0} {
		m := stopModel(t, step)
		if err := b.load(key, m, 0); err != nil {
			t.Fatal(err)
		}
		m.Config.ProbabilityCutoff = neverFires
		det, err := microwakeword.NewDetector(m.Config)
		if err != nil {
			t.Fatal(err)
		}
		alone[key] = det
	}
	if len(b.fronts) != 2 {
		t.Errorf("%d sets of features for steps of 10 and 20 ms, want 2", len(b.fronts))
	}
	heard := false
	for frame := range slices.Chunk(sweep(4), micFrame) {
		scores, _ := b.feed(frame)
		for key, det := range alone {
			det.ProcessAudio(frame)
			if want := det.SlidingAverage(); scores[key] != want {
				t.Fatalf("%s scored %v, want %v", key, scores[key], want)
			}
			heard = heard || scores[key] > 0
		}
	}
	if !heard {
		t.Error("every score was 0, so nothing was compared")
	}
}

func TestAnUnloadedModelTakesItsFeaturesWithIt(t *testing.T) {
	b := newMicroBackend()
	for _, key := range []string{"a", "b"} {
		if err := b.load(key, stopModel(t, 10), 0); err != nil {
			t.Fatal(err)
		}
	}
	b.feed(make([]int16, micFrame))
	b.unload("a")
	if scores, _ := b.feed(make([]int16, micFrame)); len(b.fronts) != 1 || len(scores) != 1 {
		t.Errorf(
			"%d sets of features and %d scores with one model left",
			len(b.fronts),
			len(scores),
		)
	}
	b.unload("b")
	if scores, _ := b.feed(make([]int16, micFrame)); len(b.fronts) != 0 || len(scores) != 0 {
		t.Errorf("%d sets of features and %d scores with no model", len(b.fronts), len(scores))
	}
}
