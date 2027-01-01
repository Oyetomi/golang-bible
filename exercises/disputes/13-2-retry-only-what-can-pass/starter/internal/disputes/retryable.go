package disputes

import "meridian/internal/failure"

// IsRetryable reports whether running the exact same command again a moment later
// could succeed. Only transient contention (ErrBusy) qualifies; permanent conflicts
// like ErrOutdated and business refusals like ErrTooMuch or ErrNotWon must never
// be retried automatically.
//
// This draft looks only at the error kind, so it retries ErrOutdated, ErrTooMuch
// and ErrNotWon.
func IsRetryable(err error) bool {
	kind := failure.KindOf(err)
	return kind == failure.KindConflict || kind == failure.KindRefused
}
