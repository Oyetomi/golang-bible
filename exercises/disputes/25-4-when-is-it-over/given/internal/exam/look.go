package exam

// A Look is what was still moving when we looked. The parts live in different programs, so
// nobody can look at all of them in one moment. Written and Stored are read last.
type Look struct {
	Waiting   int // messages in the outbox that haven't left
	InHand    int // messages at the broker that some listener hasn't finished
	Notices   int // notices in the card network's mailbox
	Following int // rounds that the chase will look at again

	// These two only grow.
	Written int64  // messages that were ever written into the outbox
	Stored  uint64 // messages that the broker has ever stored
}
