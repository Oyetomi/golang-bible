// Package web offers the shift board over HTTP, as JSON.
package web

import (
	"encoding/json"
	"net/http"

	"shiftboard/board"
)

// New returns the API of one board.
func New(b *board.Board) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /shifts", func(w http.ResponseWriter, r *http.Request) {
		// TODO: look at what this sends, above all for an empty board.
		json.NewEncoder(w).Encode(b.List())
	})
	// TODO: POST /shifts adds a shift.
	return mux
}
