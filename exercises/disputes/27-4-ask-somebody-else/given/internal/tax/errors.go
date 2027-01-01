package tax

import "meridian/internal/failure"

// KindUnavailable: the tax service was silent, or busy. Later, the same question can work.
const KindUnavailable failure.Kind = "unavailable"

var (
	// ErrUnavailable: we've asked for as long as we wanted to, and got no answer.
	ErrUnavailable = &failure.Error{Kind: KindUnavailable, Code: "tax_unavailable", Text: "the tax service isn't answering"}

	// ErrUnknownPlace: the service doesn't know this place. Somebody has to correct it.
	ErrUnknownPlace = &failure.Error{Kind: failure.KindInvalid, Code: "tax_unknown_place", Text: "the tax service doesn't know this place"}

	// ErrRefused: the service understood us and said no. It will say no again.
	ErrRefused = &failure.Error{Kind: failure.KindRefused, Code: "tax_refused", Text: "the tax service refused our question"}

	// ErrUnreadable: an answer came, and there's no rate in it that we can read. We
	// never guess a tax, so a person has to look.
	ErrUnreadable = &failure.Error{Kind: failure.KindBroken, Code: "tax_unreadable", Text: "we can't read the tax service's answer"}
)
