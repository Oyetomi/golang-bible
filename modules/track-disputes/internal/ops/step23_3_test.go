package ops_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"meridian/internal/ops"
)

func TestCircuitBreakerTransitionsAndSingleProbe(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, time.March, 5, 3, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	errTemp := errors.New("503 service unavailable")
	errPerm := errors.New("409 too late")

	cb := ops.NewCircuitBreaker(ops.BreakerConfig{
		Threshold:  3,
		Cooldown:   30 * time.Second,
		ShouldTrip: func(err error) bool { return errors.Is(err, errTemp) },
		Now:        clock,
	})

	// Permanent business refusals must NEVER trip the breaker.
	for range 10 {
		if err := cb.Do(func() error { return errPerm }); !errors.Is(err, errPerm) {
			t.Fatalf("got %v; want %v", err, errPerm)
		}
	}
	if cb.State() != ops.StateClosed {
		t.Fatalf("permanent errors tripped breaker to %v; want closed", cb.State())
	}

	// Three consecutive temporary failures open the breaker.
	for range 3 {
		_ = cb.Do(func() error { return errTemp })
	}
	if cb.State() != ops.StateOpen {
		t.Fatalf("after 3 temporary failures state is %v; want open", cb.State())
	}

	// While open, calls fail fast without touching work.
	called := 0
	err := cb.Do(func() error { called++; return nil })
	if !errors.Is(err, ops.ErrBreakerOpen) || called != 0 {
		t.Fatalf("open breaker returned err=%v called=%d; want ErrBreakerOpen and called=0", err, called)
	}

	// After cooldown, ONLY ONE goroutine may probe in HalfOpen; concurrent callers fail fast.
	advance(30 * time.Second)
	if cb.State() != ops.StateHalfOpen {
		t.Fatalf("after cooldown state is %v; want half_open", cb.State())
	}

	inProbe := make(chan struct{})
	release := make(chan struct{})
	var probeCount atomic.Int32
	var rejected atomic.Int32
	var wg sync.WaitGroup

	// Start the first probe and wait until it is inside work.
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = cb.Do(func() error {
			probeCount.Add(1)
			close(inProbe)
			<-release
			return errTemp // probe fails -> must re-open
		})
	}()
	<-inProbe

	// Throw 15 concurrent callers at the half-open breaker while the probe is in flight.
	for range 15 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := cb.Do(func() error { probeCount.Add(1); return nil }); errors.Is(err, ops.ErrBreakerOpen) {
				rejected.Add(1)
			}
		}()
	}
	close(release)
	wg.Wait()

	if probeCount.Load() != 1 {
		t.Fatalf("half-open let %d concurrent probes through; want exactly 1 to prevent thundering herd", probeCount.Load())
	}
	if rejected.Load() != 15 {
		t.Errorf("rejected=%d; want 15 concurrent callers stopped while probe ran", rejected.Load())
	}
	if cb.State() != ops.StateOpen {
		t.Fatalf("after failed probe state is %v; want open again", cb.State())
	}

	// Second cooldown expires and probe succeeds -> breaker closes.
	advance(30 * time.Second)
	if err := cb.Do(func() error { return nil }); err != nil {
		t.Fatalf("successful probe returned %v; want nil", err)
	}
	if cb.State() != ops.StateClosed {
		t.Fatalf("after successful probe state is %v; want closed", cb.State())
	}
}

func TestSlowdownSwitchAndCancel(t *testing.T) {
	t.Parallel()
	sw := ops.NewSlowdown(0)
	if err := sw.Wait(t.Context()); err != nil {
		t.Fatalf("zero slowdown returned %v; want nil", err)
	}

	sw.Set(35 * time.Millisecond)
	if got := sw.Delay(); got != 35*time.Millisecond {
		t.Fatalf("Delay() = %v; want 35ms", got)
	}
	start := time.Now()
	for range 3 {
		if err := sw.Wait(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took < 60*time.Millisecond {
		t.Errorf("3 paced calls at 35ms took %v; want >= 60ms", took)
	}

	// A cancelled context must stop waiting immediately.
	sw.Set(10 * time.Second)
	_ = sw.Wait(t.Context()) // takes immediate slot; next slot is 10s away
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	if err := sw.Wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Wait on cancelled ctx returned %v; want DeadlineExceeded", err)
	}

	sw.Set(0)
	if got := sw.Delay(); got != 0 {
		t.Errorf("after Set(0), Delay() = %v; want 0", got)
	}
}
