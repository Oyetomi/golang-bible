package ops

import (
	"context"
	"time"
)

// Slowdown is a runtime-adjustable pacing switch that an operator can dial up at three
// in the morning without redeploying.
type Slowdown struct{}

// NewSlowdown creates a Slowdown switch with the given initial delay between calls.
func NewSlowdown(initial time.Duration) *Slowdown {
	return &Slowdown{}
}

// Set changes the minimum spacing between calls immediately. Values <= 0 disable pacing.
//
// TODO: store d under a mutex.
func (s *Slowdown) Set(d time.Duration) {}

// Delay returns the current spacing between calls.
//
// TODO: return the stored delay under a mutex.
func (s *Slowdown) Delay() time.Duration { return 0 }

// Wait reserves the caller's turn and sleeps outside the lock until that turn arrives,
// returning ctx.Err() immediately if ctx is cancelled.
//
// TODO: pace consecutive callers by Delay() without holding the mutex while sleeping.
func (s *Slowdown) Wait(ctx context.Context) error { return ctx.Err() }
