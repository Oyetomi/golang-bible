package network

import "meridian/internal/disputes"

// KindUnavailable is a kind of failure that only this package has: the card network
// was silent, or busy. We don't know whether it did what we asked.
const KindUnavailable disputes.Kind = "unavailable"

var (
	// ErrUnavailable: the same request can work a moment later.
	ErrUnavailable = &disputes.Error{Kind: KindUnavailable, Code: "network_unavailable", Text: "the card network isn't answering; try again in a moment"}

	// ErrTooLate: the network's own date has passed. It isn't disputes.ErrTooLate,
	// which is about the merchant's date. This one is our fault, never the merchant's.
	ErrTooLate = &disputes.Error{Kind: disputes.KindRefused, Code: "network_date_passed", Text: "the card network takes no more evidence for this case"}

	// ErrRefused: the network understood us and said no. It will say no again.
	ErrRefused = &disputes.Error{Kind: disputes.KindRefused, Code: "network_refused", Text: "the card network refused our request"}

	// ErrUnreadable: an answer came, and it isn't one that we can read. Asking again
	// would bring the same one, so a person has to look.
	ErrUnreadable = &disputes.Error{Kind: disputes.KindBroken, Code: "network_unreadable", Text: "we can't read the card network's answer"}
)

// TryAgain reports whether the same request can work later, if nobody changes it.
func TryAgain(err error) bool {
	return disputes.KindOf(err) == KindUnavailable
}
