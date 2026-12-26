// Package web offers the shift board over HTTP, as JSON.
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"shiftboard/board"
)

// New returns the API of one board.
func New(b *board.Board) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /shifts", func(w http.ResponseWriter, r *http.Request) {
		shifts := b.List()
		if shifts == nil {
			shifts = []board.Shift{} // a nil slice would be sent as null
		}
		writeJSON(w, http.StatusOK, shifts)
	})
	mux.HandleFunc("POST /shifts", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Day  string `json:"day"`
			Role string `json:"role"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		s, err := b.Add(in.Day, in.Role)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, s)
	})
	mux.HandleFunc("POST /shifts/{id}/take", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusNotFound, board.ErrNotFound)
			return
		}
		var in struct {
			Name string `json:"name"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		s, err := b.Take(id, in.Name)
		switch {
		case errors.Is(err, board.ErrNotFound):
			writeError(w, http.StatusNotFound, err)
		case errors.Is(err, board.ErrTaken):
			writeError(w, http.StatusConflict, err)
		case err != nil:
			writeError(w, http.StatusBadRequest, err)
		default:
			writeJSON(w, http.StatusOK, s)
		}
	})
	return mux
}

// readJSON reads the body into v. No body here needs more than a few lines, so
// it stops at 64 KiB.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		return fmt.Errorf("can't read the JSON body: %w", err)
	}
	return nil
}

// writeJSON sends v. Headers must be set before WriteHeader, or they are lost.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
