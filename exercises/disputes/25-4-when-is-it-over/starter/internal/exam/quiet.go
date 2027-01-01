package exam

// Quiet reports whether the system has come to rest: nothing moves any more, and nothing
// will. now is the last look, and before is the one before it.
func Quiet(before, now Look) bool {
	return now.Waiting == 0 && now.InHand == 0 && now.Notices == 0 && now.Following == 0
}
