package messaging_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"meridian/internal/messaging"
)

func TestStep16_5_Throttle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 1. Five calls with a 30 ms throttle must be spaced across at least ~110 ms.
	var stamps []time.Time
	h := messaging.Wrap(func(_ context.Context, _ messaging.Message) error {
		stamps = append(stamps, time.Now())
		return nil
	}, messaging.Throttle(30*time.Millisecond))

	start := time.Now()
	for range 5 {
		if err := h(ctx, messaging.Message{Subject: "command.network.pass_evidence_on"}); err != nil {
			t.Fatalf("throttled call failed: %v", err)
		}
	}
	elapsed := time.Since(start)
	if elapsed < 100*time.Millisecond {
		t.Fatalf("5 calls throttled at 30ms finished in %v; want >= 100ms (Throttle did not slow the handler)", elapsed)
	}
	for i := 1; i < len(stamps); i++ {
		if gap := stamps[i].Sub(stamps[i-1]); gap < 20*time.Millisecond {
			t.Errorf("gap between call %d and %d was %v; want >= 20ms", i-1, i, gap)
		}
	}

	// 2. Context cancellation aborts waiting immediately instead of sleeping through a long interval.
	slow := messaging.Wrap(func(_ context.Context, _ messaging.Message) error {
		return nil
	}, messaging.Throttle(5*time.Second))
	if err := slow(ctx, messaging.Message{}); err != nil {
		t.Fatalf("first slow call: %v", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel()
	cstart := time.Now()
	err := slow(cctx, messaging.Message{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled throttle returned %v; want context.DeadlineExceeded", err)
	}
	if took := time.Since(cstart); took > 500*time.Millisecond {
		t.Fatalf("cancelled throttle waited %v; should abort right away on ctx.Done()", took)
	}

	// 3. Zero/negative duration passes through untouched.
	called := 0
	noop := messaging.Wrap(func(_ context.Context, _ messaging.Message) error {
		called++
		return nil
	}, messaging.Throttle(0))
	if err := noop(ctx, messaging.Message{}); err != nil || called != 1 {
		t.Fatalf("Throttle(0) = %v, called=%d; want nil, 1", err, called)
	}
}
