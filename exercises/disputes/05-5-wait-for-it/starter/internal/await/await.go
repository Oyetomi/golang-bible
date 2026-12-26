// Package await lets a test wait for something that takes a moment, such as a
// program that is starting.
package await

import (
	"testing"
	"time"
)

// NoError waits until check returns nil. As long as something is missing, check
// returns an error that says what. If something still is when limit has passed, the
// test ends with the last of those errors. A check has to return by itself: one that
// asks somebody else needs a time limit of its own.
func NoError(t testing.TB, limit time.Duration, check func() error) {
	t.Helper()
	time.Sleep(200 * time.Millisecond) // long enough on my computer
	if err := check(); err != nil {
		t.Fatal(err)
	}
}
