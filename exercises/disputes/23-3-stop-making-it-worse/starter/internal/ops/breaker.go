package ops

import (
	"errors"
	"time"
)

// BreakerState is the current position of a CircuitBreaker. The numeric values match
// the meridian_network_breaker_state Prometheus gauge.
type BreakerState int

const (
	StateClosed   BreakerState = 0
	StateHalfOpen BreakerState = 1
	StateOpen     BreakerState = 2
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
	Threshold  int
	Cooldown   time.Duration
	ShouldTrip func(error) bool
	Now        func() time.Time
}

// CircuitBreaker stops Meridian from hammering a failing partner.
type CircuitBreaker struct{}

// NewCircuitBreaker constructs a CircuitBreaker with sensible defaults.
func NewCircuitBreaker(cfg BreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{}
}

// State reports the breaker's current state at now.
//
// TODO: report StateClosed, StateHalfOpen (including when cooldown has elapsed), or StateOpen.
func (b *CircuitBreaker) State() BreakerState {
	return StateClosed
}

// Do runs work if the breaker allows it. When open, or while a single half-open probe is
// already running, Do returns ErrBreakerOpen without calling work.
//
// TODO: enforce Closed -> Open -> single-probe HalfOpen -> Closed/Open transitions.
func (b *CircuitBreaker) Do(work func() error) error {
	return work()
}
