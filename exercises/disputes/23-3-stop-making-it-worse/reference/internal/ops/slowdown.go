package ops

import (
	"context"
	"sync"
	"time"
)

// Slowdown is a runtime-adjustable pacing switch that an operator can dial up at three
// in the morning to protect a struggling downstream service without redeploying.
type Slowdown struct {
	mu       sync.Mutex
	delay    time.Duration
	nextSlot time.Time
}

// NewSlowdown creates a Slowdown switch with the given initial delay between calls.
// Zero disables pacing.
func NewSlowdown(initial time.Duration) *Slowdown {
	if initial < 0 {
		initial = 0
	}
	return &Slowdown{delay: initial}
}

// Set changes the minimum spacing between calls immediately. Values <= 0 disable pacing.
func (s *Slowdown) Set(d time.Duration) {
	if d < 0 {
		d = 0
	}
	s.mu.Lock()
	s.delay = d
	if d == 0 {
		s.nextSlot = time.Time{}
	}
	s.mu.Unlock()
}

// Delay returns the current spacing between calls.
func (s *Slowdown) Delay() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.delay
}

// Wait reserves the caller's turn and sleeps outside the lock until that turn arrives,
// returning ctx.Err() immediately if ctx is cancelled.
func (s *Slowdown) Wait(ctx context.Context) error {
	s.mu.Lock()
	delay := s.delay
	if delay <= 0 {
		s.mu.Unlock()
		return ctx.Err()
	}
	now := time.Now()
	slot := s.nextSlot
	if slot.Before(now) {
		slot = now
	}
	wait := slot.Sub(now)
	s.nextSlot = slot.Add(delay)
	s.mu.Unlock()

	if wait <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
