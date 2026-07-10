// throttle.go collapses bursty refresh triggers into calls to fn spaced at
// least interval apart (leading-edge immediate, trailing-edge coalesced).
// Ports the SHAPE of upstream's boz/go-throttle usage (gui.go:214,
// ThrottleFunc(50ms, true, gui.refresh)) without the extra dependency —
// lazydocker needs it to debounce a docker event stream this port doesn't
// have; here it only needs to collapse repeated R/r keypresses and
// profile-switch refreshes into one AWS reload per 50ms window (contract
// §2.17 "50ms render throttle for burst updates").
package ui

import (
	"sync"
	"time"
)

type throttle struct {
	mu       sync.Mutex
	interval time.Duration
	fn       func()
	timer    *time.Timer
	pending  bool
}

func newThrottle(interval time.Duration, fn func()) *throttle {
	return &throttle{interval: interval, fn: fn}
}

// Trigger runs fn immediately if no throttle window is currently open,
// otherwise marks a trailing run to fire when the open window closes.
// Concurrent-safe.
func (t *throttle) Trigger() {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.timer != nil {
		t.pending = true
		return
	}

	t.fn()
	t.timer = time.AfterFunc(t.interval, t.fire)
}

func (t *throttle) fire() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.timer = nil
	if t.pending {
		t.pending = false
		t.fn()
		t.timer = time.AfterFunc(t.interval, t.fire)
	}
}
