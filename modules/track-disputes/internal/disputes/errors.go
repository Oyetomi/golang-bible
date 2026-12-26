package disputes

import "meridian/internal/failure"

// The errors moved to a package of their own, so that other parts can use them without
// knowing the disputes. An alias is a second name for the same type, so all code that
// says disputes.Error is still right. New code says failure.Error.
type (
	Kind       = failure.Kind
	Error      = failure.Error
	FieldError = failure.FieldError
)

const (
	KindInvalid   = failure.KindInvalid
	KindNotFound  = failure.KindNotFound
	KindForbidden = failure.KindForbidden
	KindRefused   = failure.KindRefused
	KindConflict  = failure.KindConflict
	KindBroken    = failure.KindBroken
)

// KindOf returns the kind of an error, however deeply it is wrapped.
func KindOf(err error) Kind { return failure.KindOf(err) }
