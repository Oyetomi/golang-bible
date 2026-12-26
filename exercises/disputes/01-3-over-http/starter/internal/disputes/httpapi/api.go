// Package httpapi offers the disputes service over HTTP, as JSON.
package httpapi

import (
	"net/http"

	"meridian/internal/disputes"
)

type api struct{ service *disputes.Service }

// New returns the whole API as one handler.
func New(service *disputes.Service) http.Handler {
	a := api{service}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("POST /disputes", a.open)
	// TODO: GET /disputes/{id}
	// TODO: POST /disputes/{id}/evidence
	return mux
}

// health lets a monitor see that the program is alive.
func (a api) health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (a api) open(w http.ResponseWriter, r *http.Request) {
	var in disputes.Details
	if err := readJSON(w, r, &in); err != nil {
		refuse(w, err)
		return
	}
	d, err := a.service.Open(r.Context(), in)
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// refuse turns an error into an answer. It is the only place that knows which
// error gets which status and code.
func refuse(w http.ResponseWriter, err error) {
	// TODO: every error looks like our own fault now, and its text goes out as it is.
	writeJSON(w, http.StatusInternalServerError, apiError{Code: "internal", Message: err.Error()})
}
