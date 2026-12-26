package await_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/await"
)

func TestNoError(t *testing.T) {
	t.Run("what is there already costs no time", func(t *testing.T) {
		got := waitFor(t, time.Minute, 0)
		if got.failed != "" || got.took > 0 {
			t.Errorf("check returned nil at the first call. NoError took %v and said %q; want no time and no failure", got.took, got.failed)
		}
	})
	t.Run("what takes 3 seconds is waited for, and not much longer", func(t *testing.T) {
		got := waitFor(t, time.Minute, 3*time.Second)
		if got.failed != "" {
			t.Errorf("check returned nil after 3 seconds, and the limit was a minute. NoError ended the test after %v with %q", got.took, got.failed)
		} else if got.took < 3*time.Second || got.took > 3500*time.Millisecond {
			t.Errorf("check returned nil after 3 seconds, and NoError took %v; want half a second more at most", got.took)
		}
	})
	t.Run("what never comes ends the test at the limit, with the last reason", func(t *testing.T) {
		got := waitFor(t, 5*time.Second, time.Hour)
		if got.failed == "" {
			t.Fatalf("check never returned nil, and NoError didn't end the test in %v", got.took)
		}
		if got.took < 5*time.Second || got.took > 6*time.Second {
			t.Errorf("the limit was 5 seconds, and NoError ended the test after %v; want 5 seconds", got.took)
		}
		if want := fmt.Sprintf("this was call number %d", got.calls); !strings.Contains(got.failed, want) {
			t.Errorf("the last error of check was %q, and NoError ended the test with %q; want the last error in it", want, got.failed)
		}
	})
	t.Run("waiting doesn't keep the computer busy", func(t *testing.T) {
		if got := waitFor(t, time.Minute, 3*time.Second); got.calls > 1000 {
			t.Errorf("in %v NoError called check %d times; want a pause between two calls", got.took, got.calls)
		}
	})
}

type result struct {
	took   time.Duration
	calls  int
	failed string // what NoError ended the test with
}

// waitFor calls NoError with something that takes a while. The clock belongs to the
// test: when everybody waits, it jumps, so an hour is over at once.
func waitFor(t *testing.T, limit, needs time.Duration) (got result) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		done := make(chan struct{})
		go func() { // Fatal ends the goroutine of its test, so it gets one of its own
			defer close(done)
			defer func() { got.took = time.Since(began) }()
			await.NoError(&witness{t, &got.failed}, limit, func() error {
				if got.calls++; got.calls > 1_000_000 {
					runtime.Goexit() // without a pause, this clock never moves
				}
				if time.Since(began) >= needs {
					return nil
				}
				return fmt.Errorf("this was call number %d", got.calls)
			})
		}()
		<-done
	})
	return got
}

// A witness stands in for the *testing.T of a test that may fail.
type witness struct {
	testing.TB
	said *string
}

func (w *witness) Helper()                           {}
func (w *witness) Error(args ...any)                 { *w.said += fmt.Sprintln(args...) }
func (w *witness) Errorf(format string, args ...any) { *w.said += fmt.Sprintf(format, args...) }
func (w *witness) FailNow()                          { *w.said += "FailNow"; runtime.Goexit() }
func (w *witness) Fatal(args ...any)                 { w.Error(args...); runtime.Goexit() }
func (w *witness) Fatalf(format string, args ...any) { w.Errorf(format, args...); runtime.Goexit() }
