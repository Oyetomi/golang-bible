package fanout

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// running counts the requests that have started and not yet ended.
type running struct{ atomic.Int64 }

// vendor answers after wait. When its context is cancelled it needs one more
// second to tidy up, like a real connection that has to be closed.
func (r *running) vendor(name string, wait time.Duration, cents int, err error) Vendor {
	return Vendor{Name: name, Fetch: func(ctx context.Context) (int, error) {
		r.Add(1)
		defer r.Add(-1)
		select {
		case <-time.After(wait):
			return cents, err
		case <-ctx.Done():
			time.Sleep(time.Second)
			return 0, ctx.Err()
		}
	}}
}

// fakeTime runs f with a clock on which an hour of waiting passes at once. When
// a goroutine can never continue, it says so in plain words instead of a panic.
func fakeTime(t *testing.T, f func(t *testing.T)) {
	defer func() {
		switch p := recover(); {
		case p == nil:
		case strings.Contains(fmt.Sprint(p), "blocked goroutines remain"):
			t.Error("a goroutine started by Collect is stuck forever; is it sending to a channel that nobody reads any more?")
		case strings.Contains(fmt.Sprint(p), "deadlock"):
			t.Error("Collect never returns: every goroutine is waiting for another one")
		default:
			panic(p)
		}
	}()
	synctest.Test(t, f)
}

func TestCollect(t *testing.T) {
	offline := errors.New("vendor offline")

	t.Run("three requests of one second take one second together", func(t *testing.T) {
		fakeTime(t, func(t *testing.T) {
			var r running
			start := time.Now()
			_, err := Collect(t.Context(), []Vendor{
				r.vendor("a", time.Second, 100, nil),
				r.vendor("b", time.Second, 101, nil),
				r.vendor("c", time.Second, 102, nil),
			})
			if took := time.Since(start); took != time.Second || err != nil {
				t.Errorf("Collect took %v and its error is %v; want 1s and no error", took, err)
			}
		})
	})
	t.Run("the quotes keep the order of the vendors", func(t *testing.T) {
		fakeTime(t, func(t *testing.T) {
			var r running
			got, err := Collect(t.Context(), []Vendor{
				r.vendor("slow", 3*time.Second, 100, nil),
				r.vendor("fast", 1*time.Second, 101, nil),
				r.vendor("medium", 2*time.Second, 102, nil),
			})
			want := []Quote{{"slow", 100}, {"fast", 101}, {"medium", 102}}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("Collect = %v, %v; want %v and no error", got, err, want)
			}
		})
	})
	t.Run("a vendor's error reaches the caller", func(t *testing.T) {
		fakeTime(t, func(t *testing.T) {
			var r running
			_, err := Collect(t.Context(), []Vendor{r.vendor("a", time.Second, 0, offline)})
			if !errors.Is(err, offline) {
				t.Errorf("the only vendor failed and Collect's error is %v, want %q", err, offline)
			}
		})
	})
	t.Run("one failure stops the other requests", func(t *testing.T) {
		fakeTime(t, func(t *testing.T) {
			var r running
			start := time.Now()
			_, err := Collect(t.Context(), []Vendor{
				r.vendor("slow", time.Hour, 100, nil),
				r.vendor("broken", time.Second, 0, offline),
			})
			if !errors.Is(err, offline) {
				t.Errorf("one of two vendors failed and Collect's error is %v, want %q", err, offline)
			}
			if took := time.Since(start); took > time.Minute {
				t.Errorf("a vendor failed after 1s, but Collect went on for %v", took)
			}
			if n := r.Load(); n != 0 {
				t.Errorf("Collect returned with requests still running: %d, want 0", n)
			}
		})
	})
	t.Run("cancelling stops every request before Collect returns", func(t *testing.T) {
		fakeTime(t, func(t *testing.T) {
			var r running
			ctx, cancel := context.WithCancel(t.Context())
			time.AfterFunc(time.Second, cancel)
			start := time.Now()
			_, err := Collect(ctx, []Vendor{
				r.vendor("a", time.Hour, 100, nil),
				r.vendor("b", time.Hour, 101, nil),
			})
			if !errors.Is(err, context.Canceled) {
				t.Errorf("the caller cancelled and Collect's error is %v, want %q", err, context.Canceled)
			}
			if took := time.Since(start); took > time.Minute {
				t.Errorf("the caller cancelled after 1s, but Collect went on for %v", took)
			}
			if n := r.Load(); n != 0 {
				t.Errorf("Collect returned with requests still running: %d, want 0", n)
			}
		})
	})
	t.Run("nothing starts when the context is already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var calls atomic.Int64
		_, err := Collect(ctx, []Vendor{{"a", func(context.Context) (int, error) {
			calls.Add(1)
			return 100, nil
		}}})
		if n := calls.Load(); n != 0 || !errors.Is(err, context.Canceled) {
			t.Errorf("Collect made %d requests and its error is %v; want 0 requests and %q", n, err, context.Canceled)
		}
	})
}
