package ops

import (
	"cmp"
	"errors"
	"sync"
	"time"
)

// BreakerState is the current position of a CircuitBreaker. The numeric values match
// the meridian_network_breaker_state Prometheus gauge.
type BreakerState int

const (
	StateClosed   BreakerState = 0 // normal traffic passes through
	StateHalfOpen BreakerState = 1 // one probe is testing whether the dependency recovered
	StateOpen     BreakerState = 2 // failing fast without calling the dependency
)

func (s BreakerState) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateHalfOpen:
		return "half_open"
	case StateOpen:
		return "open"
	default:
		return "unknown"
	}
}

// ErrBreakerOpen is returned immediately when the circuit breaker is open or when a
// half-open probe is already in flight.
var ErrBreakerOpen = errors.New("circuit breaker is open")

// BreakerConfig configures a CircuitBreaker.
type BreakerConfig struct {
	// Threshold is the number of consecutive trippable failures before opening. Default 5.
	Threshold int
	// Cooldown is how long the breaker stays open before allowing one probe. Default 30s.
	Cooldown time.Duration
	// ShouldTrip reports whether err indicates an availability failure (5xx, timeout,
	// connection error) rather than a business refusal. Nil treats every non-nil error as trippable.
	ShouldTrip func(error) bool
	// Now returns the current time. Nil uses time.Now.
	Now func() time.Time
}

// CircuitBreaker stops Meridian from hammering a failing partner (such as the card
// network) and tying up worker slots while the partner is down.
type CircuitBreaker struct {
	threshold  int
	cooldown   time.Duration
	shouldTrip func(error) bool
	now        func() time.Time

	mu            sync.Mutex
	state         BreakerState
	failures      int
	openUntil     time.Time
	probeInFlight bool
}

// NewCircuitBreaker constructs a CircuitBreaker with sensible defaults.
func NewCircuitBreaker(cfg BreakerConfig) *CircuitBreaker {
	shouldTrip := cfg.ShouldTrip
	if shouldTrip == nil {
		shouldTrip = func(err error) bool { return err != nil }
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &CircuitBreaker{
		threshold:  cmp.Or(cfg.Threshold, 5),
		cooldown:   cmp.Or(cfg.Cooldown, 30*time.Second),
		shouldTrip: shouldTrip,
		now:        now,
		state:      StateClosed,
	}
}

// State reports the breaker's current state at now (reflecting cooldown expiry as HalfOpen).
func (b *CircuitBreaker) State() BreakerState {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == StateOpen && !b.now().Before(b.openUntil) {
		return StateHalfOpen
	}
	return b.state
}

// Do runs work if the breaker allows it. When open, or while a single half-open probe is
// already running, Do returns ErrBreakerOpen without calling work.
func (b *CircuitBreaker) Do(work func() error) error {
	isProbe, err := b.allow()
	if err != nil {
		return err
	}
	panicked := true
	defer func() {
		if panicked {
			b.record(isProbe, true)
		}
	}()
	err = work()
	panicked = false
	b.record(isProbe, err != nil && b.shouldTrip(err))
	return err
}

func (b *CircuitBreaker) allow() (isProbe bool, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case StateClosed:
		return false, nil
	case StateOpen:
		if b.now().Before(b.openUntil) {
			return false, ErrBreakerOpen
		}
		b.state = StateHalfOpen
		b.probeInFlight = true
		return true, nil
	case StateHalfOpen:
		if b.probeInFlight {
			return false, ErrBreakerOpen
		}
		b.probeInFlight = true
		return true, nil
	default:
		return false, ErrBreakerOpen
	}
}

func (b *CircuitBreaker) record(isProbe, tripped bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if isProbe {
		b.probeInFlight = false
		if tripped {
			b.state = StateOpen
			b.openUntil = b.now().Add(b.cooldown)
			b.failures = b.threshold
			return
		}
		b.state = StateClosed
		b.failures = 0
		return
	}
	if !tripped {
		b.failures = 0
		return
	}
	b.failures++
	if b.failures >= b.threshold {
		b.state = StateOpen
		b.openUntil = b.now().Add(b.cooldown)
	}
}
