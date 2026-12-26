package web

import (
	"net/http"
	"time"
)

// Limit gives every client address a bucket of perMinute tokens, refilled at
// perMinute tokens a minute. A request without a token gets 429. perMinute is
// at least 1. now tells the time, so a test can use a clock of its own.
func Limit(perMinute int, now func() time.Time, next http.Handler) http.Handler {
	// TODO: return a handler that takes a token before it calls next.
	return next
}
