package ownership

import "sync"

type Owner[T comparable] struct {
	mu                         sync.Mutex
	playback                   func(T) any
	held, live                 T
	heldPlayback, livePlayback any
	hasHeld, hasLive           bool
}

func New[T comparable](playback func(T) any) *Owner[T] { return &Owner[T]{playback: playback} }

func (o *Owner[T]) Get() (T, bool) { o.mu.Lock(); defer o.mu.Unlock(); return o.held, o.hasHeld }
func (o *Owner[T]) Set(source T) {
	playback := o.playback(source)
	o.mu.Lock()
	o.held, o.hasHeld, o.heldPlayback = source, true, playback
	o.mu.Unlock()
}

func (o *Owner[T]) Clear() { o.mu.Lock(); var zero T; o.held, o.hasHeld = zero, false; o.mu.Unlock() }

func (o *Owner[T]) Begin(source T) (displaced []T, fresh bool) {
	playback := o.playback(source)
	o.mu.Lock()
	defer o.mu.Unlock()
	fresh = o.livePlayback != playback
	if o.hasLive && o.livePlayback != playback {
		displaced = append(displaced, o.live)
	}
	if o.hasHeld && o.heldPlayback != playback &&
		(!o.hasLive || o.heldPlayback != o.livePlayback) {
		displaced = append(displaced, o.held)
	}
	o.live, o.hasLive = source, true
	o.held, o.hasHeld = source, true
	o.livePlayback, o.heldPlayback = playback, playback
	return displaced, fresh
}

func (o *Owner[T]) End(source T) {
	playback := o.playback(source)
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.livePlayback == playback && (!o.hasLive || o.live == source) {
		o.resetLocked()
	}
}

func (o *Owner[T]) ResetSession() {
	o.mu.Lock()
	o.resetLocked()
	o.mu.Unlock()
}

func (o *Owner[T]) resetLocked() {
	var zero T
	o.live, o.hasLive, o.livePlayback = zero, false, nil
}

// Release leaves nothing of the source to stop; its playback stays the session until End or ResetSession.
func (o *Owner[T]) Release(source T) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	var zero T
	if o.hasLive && o.live == source {
		o.live, o.hasLive = zero, false
	}
	if !o.hasHeld || o.held != source {
		return false
	}
	o.held, o.hasHeld = zero, false
	return true
}
