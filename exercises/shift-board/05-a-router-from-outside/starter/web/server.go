package web

import (
	"net/http"
	"time"

	"shiftboard/board"
)

// Server is everything the program serves: the shift board behind a rate limit,
// and /healthz, which tells a monitor that the program is alive.
func Server(b *board.Board, perMinute int, now func() time.Time) http.Handler {
	// TODO: this limits every address, and /healthz isn't there yet.
	return Limit(perMinute, now, New(b))
}
