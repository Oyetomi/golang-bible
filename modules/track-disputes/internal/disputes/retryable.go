package disputes

import "errors"

// IsRetryable reports whether running the exact same command again a moment later
// could succeed. Only transient lock/serialization contention (ErrBusy) qualifies.
//
// ErrOutdated shares KindConflict with ErrBusy, yet is permanent: the dispute's
// version only goes up, so re-sending the same command can never match seen_version.
// Business refusals such as ErrTooMuch and ErrNotWon are likewise permanent.
func IsRetryable(err error) bool {
	return errors.Is(err, ErrBusy)
}
