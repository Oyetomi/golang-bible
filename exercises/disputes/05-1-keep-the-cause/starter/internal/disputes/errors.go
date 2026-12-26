package disputes

// A Kind says what a failure means for whoever asked, and what they can do now.
type Kind string

const (
	KindInvalid   Kind = "invalid"   // what they sent can't be right; correct it first
	KindNotFound  Kind = "not found" // for this caller, there is no such dispute
	KindForbidden Kind = "forbidden" // we know who is asking, and they may not do this
	KindRefused   Kind = "refused"   // a rule says no, and it will say no again
	KindConflict  Kind = "conflict"  // somebody else was in the way; try again in a moment
	KindBroken    Kind = "broken"    // our own trouble; callers learn that it happened, and no more
)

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

// Because says what really happened.
func (e *Error) Because(cause error) error {
	e.cause = cause
	return e
}

// KindOf returns the kind of an error. An error that nobody has written for
// callers is our own trouble.
func KindOf(err error) Kind {
	if e, ok := err.(*Error); ok {
		return e.Kind
	}
	return KindBroken
}
