package exam

// Quiet reports whether the system has come to rest: nothing moves any more, and nothing
// will. now is the last look, and before is the one before it.
func Quiet(before, now Look) bool {
	still := now.Waiting == 0 && now.InHand == 0 && now.Notices == 0 && now.Following == 0
	// A message can slip past one look: it leaves the outbox after we've asked the broker.
	// But then something was stored or written since the look before.
	return still && now.Written == before.Written && now.Stored == before.Stored
}
