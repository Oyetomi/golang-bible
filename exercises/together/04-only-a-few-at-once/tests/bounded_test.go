package bounded

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestRun(t *testing.T) {
	// measure runs n jobs of one second on a fake clock.
	measure := func(t *testing.T, limit, n int) (done, most int64, took time.Duration) {
		synctest.Test(t, func(t *testing.T) {
			var running, highest, finished atomic.Int64
			jobs := make([]func(), n)
			for i := range jobs {
				jobs[i] = func() {
					now := running.Add(1)
					for old := highest.Load(); now > old && !highest.CompareAndSwap(old, now); old = highest.Load() {
					}
					time.Sleep(time.Second)
					running.Add(-1)
					finished.Add(1)
				}
			}
			start := time.Now()
			Run(limit, jobs)
			done, most, took = finished.Load(), highest.Load(), time.Since(start)
		})
		return done, most, took
	}
	t.Run("every job runs", func(t *testing.T) {
		if done, _, _ := measure(t, 2, 6); done != 6 {
			t.Errorf("%d of 6 jobs had finished when Run returned", done)
		}
	})
	t.Run("the limit is never passed", func(t *testing.T) {
		if _, most, _ := measure(t, 2, 6); most > 2 {
			t.Errorf("%d jobs ran at once, the limit is 2", most)
		}
	})
	t.Run("the limit is used fully", func(t *testing.T) {
		if _, _, took := measure(t, 2, 6); took != 3*time.Second {
			t.Errorf("six jobs of 1s with a limit of 2 took %v, want 3s", took)
		}
	})
}
