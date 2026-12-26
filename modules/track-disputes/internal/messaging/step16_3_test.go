package messaging_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

var (
	errDown   = errors.New("the mail server is down")
	errNobody = errors.New("there is no merchant M-0")
)

// failing returns a handler that fails with each of errs in turn, and then succeeds.
// The number says how often it was called.
func failing(errs ...error) (messaging.Handler, *int) {
	calls := 0
	return func(context.Context, messaging.Message) error {
		calls++
		if calls <= len(errs) {
			return errs[calls-1]
		}
		return nil
	}, &calls
}

func TestRetry(t *testing.T) {
	t.Run("a failure that is over in a moment never leaves the listener's hand", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handle, calls := failing(errDown, errDown)
			err := call(t, messaging.Retry(3, 50*time.Millisecond)(handle), news(t, "D-17"))
			if err != nil || *calls != 3 {
				t.Errorf("the third call would succeed. There were %d calls, and the result is %v, want 3 and nil", *calls, err)
			}
		})
	})

	t.Run("after the last try, the failure goes on to whoever is outside", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handle, calls := failing(errDown, errDown, errDown, errDown)
			begin := time.Now()
			err := call(t, messaging.Retry(3, 50*time.Millisecond)(handle), news(t, "D-17"))
			if !errors.Is(err, errDown) || *calls != 3 {
				t.Errorf("there were %d calls, and the result is %v, want 3 and %q", *calls, err, errDown)
			}
			// Between half of 50 and all of 50, then between half of 100 and all of 100. After
			// the last try there's nothing to wait for.
			if took := time.Since(begin); took < 75*time.Millisecond || took > 150*time.Millisecond {
				t.Errorf("3 tries with a first pause of 50ms took %v, want 75ms to 150ms", took)
			}
		})
	})

	for _, tc := range []struct {
		name string
		err  error
	}{
		{"a permanent failure is not tried again", messaging.Permanent(errNobody)},
		{"nor is one that was wrapped on the way", fmt.Errorf("mail about D-17: %w", messaging.Permanent(errNobody))},
		{"nor is a message that nobody can read", messaging.Malformed(errors.New("no JSON"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				handle, calls := failing(tc.err, tc.err, tc.err)
				err := call(t, messaging.Retry(3, 50*time.Millisecond)(handle), news(t, "D-17"))
				if err == nil || *calls != 1 {
					t.Errorf("%d calls, and the result is %v; want 1 call and the failure", *calls, err)
				}
			})
		})
	}

	t.Run("when the time is up during a pause, it ends at once with the handler's own error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handle, calls := failing(errDown, errDown, errDown)
			begin := time.Now()
			err := call(t, messaging.Wrap(handle, messaging.TimeLimit(100*time.Millisecond), messaging.Retry(3, time.Second)), news(t, "D-17"))
			if took := time.Since(begin); took != 100*time.Millisecond || *calls != 1 {
				t.Errorf("the limit is 100ms and the first pause at least 500ms. It took %v and %d calls, want 100ms and 1", took, *calls)
			}
			if !errors.Is(err, errDown) {
				t.Errorf("the result is %q. What happened is %q, and that's what belongs in the log", err, errDown)
			}
		})
	})
}

func TestPause(t *testing.T) {
	const first, longest = time.Second, 10 * time.Minute
	t.Run("each pause can be twice as long as the last, up to the longest", func(t *testing.T) {
		for failures, whole := range map[int]time.Duration{
			1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second, 10: 512 * time.Second,
			11: longest, 12: longest, 200: longest, math.MaxInt32: longest,
		} {
			for range 100 {
				if got := messaging.Pause(first, longest, failures); got < whole/2 || got > whole {
					t.Errorf("Pause(1s, 10m, %d) = %v, want %v to %v", failures, got, whole/2, whole)
					break
				}
			}
		}
	})

	t.Run("two messages that failed together don't come back together", func(t *testing.T) {
		seen := map[time.Duration]bool{}
		for range 100 {
			seen[messaging.Pause(first, longest, 5)] = true
		}
		if len(seen) < 50 {
			t.Errorf("100 pauses after the fifth failure had %d different lengths; nearly all of them should differ", len(seen))
		}
	})
}

func TestRetryInTheRouter(t *testing.T) {
	t.Run("a turn with two failures and a success is one success", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			handle, turns := notify(t, silent, func(context.Context, contracts.DisputeOpened) error {
				if calls++; calls < 3 {
					return errDown
				}
				return nil
			})
			err := call(t, handle, news(t, "D-17"))
			if got := turns.got(); err != nil || calls != 3 || len(got) != 1 || got[0].err != nil {
				t.Errorf("%d calls, the result is %v, and Count was told %+v; want 3 calls, and one turn without an error", calls, err, got)
			}
		})
	})

	t.Run("a panic can be over in a moment, too", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			handle, _ := notify(t, silent, func(context.Context, contracts.DisputeOpened) error {
				if calls++; calls == 1 {
					panic("nobody expected this")
				}
				return nil
			})
			if err := call(t, handle, news(t, "D-17")); err != nil || calls != 2 {
				t.Errorf("the first call panics and the second works. There were %d calls, and the result is %v", calls, err)
			}
		})
	})

	t.Run("all tries together have 3 seconds, and not 3 each", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			handle, _ := notify(t, silent, func(ctx context.Context, _ contracts.DisputeOpened) error {
				calls++
				<-ctx.Done() // a mail server that never answers
				return ctx.Err()
			})
			begin := time.Now()
			err := call(t, handle, news(t, "D-17"))
			if took := time.Since(begin); took != 3*time.Second || err == nil {
				t.Errorf("a handler that always hangs kept the line waiting for %v with %d calls, and the result is %v; want 3s and an error", took, calls, err)
			}
		})
	})

	t.Run("content that can't be read is malformed, and isn't read again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handle, _ := notify(t, silent, func(context.Context, contracts.DisputeOpened) error { return nil })
			begin := time.Now()
			err := call(t, handle, raw(t, opened, `{"dispute_id":`))
			if err == nil || messaging.ClassOf(err) != messaging.ClassMalformed {
				t.Errorf("the content breaks off in the middle. The error is %v, of the class %q, want %q", err, messaging.ClassOf(err), messaging.ClassMalformed)
			}
			if took := time.Since(begin); took != 0 {
				t.Errorf("it took %v, so it was tried again", took)
			}
		})
	})
}
