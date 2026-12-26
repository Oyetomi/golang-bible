// Package await lets a test wait for something that takes a moment, such as a
// program that is starting.
package await

import (
	"testing"
	"time"
)

// pause is the time between two looks. It's short for a person and long for a
// computer, so waiting costs next to nothing.
const pause = 10 * time.Millisecond

// NoError waits until check returns nil. As long as something is missing, check
// returns an error that says what. If something still is when limit has passed, the
// test ends with the last of those errors. A check has to return by itself: one that
// asks somebody else needs a time limit of its own.
func NoError(t testing.TB, limit time.Duration, check func() error) {
	t.Helper()
	for end := time.Now().Add(limit); ; time.Sleep(pause) {
		err := check()
		if err == nil {
			return
		}
		if !time.Now().Before(end) {
			t.Fatalf("still not after %v: %v", limit, err)
		}
	}
}
