package contracts

// What each message is about. All of these are about a dispute, so everything that
// happens to one dispute can stay in order. A new message needs a line here, or it
// doesn't compile as an Event or a Command.

func (e DisputeOpened) About() string  { return e.DisputeID }
func (e EvidenceSent) About() string   { return e.DisputeID }
func (c PassEvidenceOn) About() string { return c.DisputeID }
