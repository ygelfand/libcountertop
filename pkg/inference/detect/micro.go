package detect

import (
	"cmp"
	"fmt"

	"github.com/zserge/microwakeword"

	"github.com/ygelfand/libcountertop/pkg/inference/microfrontend"
	"github.com/ygelfand/libcountertop/pkg/inference/wake"
)

const neverFires = 1.1

// microwakeword reads a feature step of 0 as 20 ms.
const defaultStep = 20

// microBackend works out the features once for every model with the same feature step.
type microBackend struct {
	fronts map[int]*microFront
	scores map[string]float64
}

type microFront struct {
	features *microFeatures
	dets     map[string]*microwakeword.Detector
}

func newMicroBackend() *microBackend {
	return &microBackend{fronts: map[int]*microFront{}, scores: map[string]float64{}}
}

func (b *microBackend) load(key string, m wake.Model, _ int) error {
	cfg := m.Config
	cfg.ProbabilityCutoff = neverFires

	det, err := microwakeword.NewDetector(cfg)
	if err != nil {
		return fmt.Errorf("wake: loading %s: %w", m.Path, err)
	}
	b.unload(key)
	step := cmp.Or(cfg.FeaturesStepMs, defaultStep)
	f, ok := b.fronts[step]
	if !ok {
		f = &microFront{
			features: newMicroFeatures(step),
			dets:     map[string]*microwakeword.Detector{},
		}
		b.fronts[step] = f
	}
	f.dets[key] = det
	return nil
}

func (b *microBackend) unload(key string) {
	for step, f := range b.fronts {
		delete(f.dets, key)
		if len(f.dets) == 0 {
			delete(b.fronts, step)
		}
	}
	delete(b.scores, key)
}

func (b *microBackend) feed(frame []int16) (map[string]float64, bool) {
	for _, f := range b.fronts {
		features := f.features.of(frame)
		for key, det := range f.dets {
			det.ProcessFeatures(features)
			b.scores[key] = det.SlidingAverage()
		}
	}
	return b.scores, true
}

func (b *microBackend) close() { clear(b.fronts) }

var microConfig = microfrontend.Config{
	Rate:     16000,
	WindowMs: 30,
	Channels: 40,
	Lower:    125,
	Upper:    7500,
}

type microFeatures struct {
	front   *microfrontend.Frontend
	step    int
	pending []int16
}

func newMicroFeatures(stepMs int) *microFeatures {
	return &microFeatures{
		front: microfrontend.New(microConfig),
		step:  microConfig.Rate * stepMs / 1000,
	}
}

func (f *microFeatures) of(samples []int16) [][]int8 {
	f.pending = append(f.pending, samples...)
	var out [][]int8
	at := 0
	for ; len(f.pending)-at >= f.front.Window(); at += f.step {
		raw := f.front.Process(f.pending[at:])
		row := make([]int8, len(raw))
		for i, v := range raw {
			row[i] = quantized(v)
		}
		out = append(out, row)
	}
	f.pending = f.pending[:copy(f.pending, f.pending[at:])]
	return out
}

// quantized is microWakeWord's input scale: 0 to 666 over the int8 range.
func quantized(v uint16) int8 {
	return int8(min((int32(v)*256+333)/666-128, 127))
}
