// Package failure holds errors that are written for whoever asked, and the few kinds of
// them. Every part may use it, so nothing about any part belongs in here.
package failure

import "errors"

// A Kind says what a failure means for whoever asked, and what they can do now.
type Kind string

const (
	KindInvalid   Kind = "invalid"   // what they sent can't be right; correct it first
	KindNotFound  Kind = "not found" // for this caller, there is no such thing
	KindForbidden Kind = "forbidden" // we know who is asking, and they may not do this
	KindRefused   Kind = "refused"   // a rule says no, and it will say no again
	KindConflict  Kind = "conflict"  // somebody else was in the way; try again in a moment
	KindBroken    Kind = "broken"    // our own trouble; callers learn that it happened, and no more
)

// A FieldError says what is wrong with one field. Field is the name that the caller used,
// such as "amount_cents".
type FieldError struct {
	Field   string
	Message string
}

// An Error is a failure that was written for whoever asked. Its code and its text
// go out to callers, so nothing about our inside belongs in them. What really
// happened is the cause. That's for our log only.
type Error struct {
	Kind   Kind
	Code   string       // for programs; it never changes its meaning
	Text   string       // for people; we may reword it any day
	Fields []FieldError // with KindInvalid, what is wrong with each field
	cause  error
}

// Error says everything: what callers are told, and the cause behind it. So it's
// for our log, and callers get Text.
func (e *Error) Error() string {
	text := e.Text
	for i, f := range e.Fields {
		if i == 0 {
			text += ": "
		} else {
			text += ", "
		}
		text += f.Field + " " + f.Message
	}
	if e.cause != nil {
		text += ": " + e.cause.Error()
	}
	return text
}

// Because returns a copy of e that carries the cause. It leaves e alone, because an error
// such as disputes.ErrBusy is a single value that all requests share.
func (e *Error) Because(cause error) error {
	copied := *e
	copied.cause = cause
	return &copied
}

// Unwrap shows errors.Is and errors.As the way to the cause.
func (e *Error) Unwrap() error { return e.cause }

// Is makes errors.Is compare codes and not addresses. So the copy that Because
// makes of an error is still that error.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// KindOf returns the kind of an error, however deeply it is wrapped. An error that
// nobody has written for callers is our own trouble.
func KindOf(err error) Kind {
	if e, ok := errors.AsType[*Error](err); ok && e.Kind != "" {
		return e.Kind
	}
	return KindBroken
}
