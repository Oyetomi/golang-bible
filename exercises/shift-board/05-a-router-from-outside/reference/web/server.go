package web

import (
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"shiftboard/board"
)

// Server is everything the program serves: the shift board behind a rate limit,
// and /healthz, which tells a monitor that the program is alive.
func Server(b *board.Board, perMinute int, now func() time.Time) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok\n")
	})
	r.Group(func(r chi.Router) {
		// In a group, chi calls this once for every route, and every call makes
		// new buckets. One Mount keeps it to one set for the whole board.
		r.Use(func(next http.Handler) http.Handler { return Limit(perMinute, now, next) })
		r.Mount("/", New(b))
	})
	return r
}
