package worker

import "context"

// Work runs jobs until the channel closes or ctx is cancelled. It returns how
// many jobs were done and, when it was cancelled, why.
func Work(ctx context.Context, jobs <-chan func()) (done int, err error) {
	// TODO: listen for the cancellation as well.
	for job := range jobs {
		job()
		done++
	}
	return done, nil
}
