package main

import (
	"sync"
	"time"
)

// Breaker stops calls to a model that keeps failing. After `trip`
// failures in a row it opens. When `rest` has passed, it lets one call
// through as a test: success closes it, failure opens it again.
type Breaker struct {
	mu        sync.Mutex
	now       func() time.Time
	trip      int
	rest      time.Duration
	failures  int
	openUntil time.Time
	testing   bool
}

func (b *Breaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failures < b.trip {
		return true
	}
	if b.testing || b.now().Before(b.openUntil) {
		return false
	}
	b.testing = true
	return true
}

func (b *Breaker) Record(ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.testing = false
	if ok {
		b.failures = 0
		return
	}
	b.failures++
	if b.failures >= b.trip {
		b.openUntil = b.now().Add(b.rest)
	}
}

// Skip ends a test that told us nothing.
func (b *Breaker) Skip() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.testing = false
}

// RetryBudget lets retries be at most a tenth of the traffic. Every new
// bundle puts in one tenth of a retry, and a retry takes out a whole one.
type RetryBudget struct {
	mu     sync.Mutex
	tenths int // starts full
}

const fullBudget = 50 // five retries saved up

func (r *RetryBudget) Bundle() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tenths = min(r.tenths+1, fullBudget)
}

func (r *RetryBudget) Take() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tenths < 10 {
		return false
	}
	r.tenths -= 10
	return true
}
