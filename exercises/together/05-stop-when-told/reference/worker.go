package worker

import "context"

// Work runs jobs until the channel closes or ctx is cancelled. It returns how
// many jobs were done and, when it was cancelled, why.
func Work(ctx context.Context, jobs <-chan func()) (done int, err error) {
	for {
		select {
		case <-ctx.Done():
			return done, ctx.Err()
		case job, open := <-jobs:
			if !open {
				return done, nil
			}
			job()
			done++
		}
	}
}
