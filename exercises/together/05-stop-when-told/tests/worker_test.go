package worker

import (
	"context"
	"errors"
	"testing"
	"time"
)

type result struct {
	done int
	err  error
}

func start(ctx context.Context, jobs <-chan func()) <-chan result {
	out := make(chan result, 1)
	go func() {
		done, err := Work(ctx, jobs)
		out <- result{done, err}
	}()
	return out
}

func wait(t *testing.T, out <-chan result) result {
	t.Helper()
	select {
	case r := <-out:
		return r
	case <-time.After(time.Second):
		t.Fatal("the worker was still running a second later")
		return result{}
	}
}

func TestWork(t *testing.T) {
	t.Run("it finishes the jobs and stops when the channel closes", func(t *testing.T) {
		jobs := make(chan func(), 3)
		for range 3 {
			jobs <- func() {}
		}
		close(jobs)
		if r := wait(t, start(t.Context(), jobs)); r.done != 3 || r.err != nil {
			t.Errorf("Work = %d, %v; want 3 and no error", r.done, r.err)
		}
	})
	t.Run("it stops when cancelled while waiting", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		jobs := make(chan func())
		out := start(ctx, jobs)
		jobs <- func() {}
		jobs <- func() {}
		cancel()
		if r := wait(t, out); r.done != 2 || !errors.Is(r.err, context.Canceled) {
			t.Errorf("Work = %d, %v; want 2 and context canceled", r.done, r.err)
		}
	})
}
