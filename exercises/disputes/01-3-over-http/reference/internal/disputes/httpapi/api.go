// Package httpapi offers the disputes service over HTTP, as JSON.
package httpapi

import (
	"errors"
	"log"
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
	mux.HandleFunc("GET /disputes/{id}", a.get)
	mux.HandleFunc("POST /disputes/{id}/evidence", a.sendEvidence)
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
	writeJSON(w, http.StatusCreated, d)
}

func (a api) get(w http.ResponseWriter, r *http.Request) {
	d, err := a.service.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a api) sendEvidence(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := readJSON(w, r, &in); err != nil {
		refuse(w, err)
		return
	}
	d, err := a.service.SendEvidence(r.Context(), r.PathValue("id"), in.Text)
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// refuse turns an error into an answer. It is the only place that knows which
// error gets which status and code.
func refuse(w http.ResponseWriter, err error) {
	if invalid, ok := errors.AsType[*disputes.ValidationError](err); ok {
		writeJSON(w, http.StatusUnprocessableEntity, apiError{
			Code: "validation_failed", Message: "some fields are not valid", Fields: invalid.Fields,
		})
		return
	}
	status, code := http.StatusInternalServerError, "internal"
	switch {
	case errors.Is(err, errBadJSON):
		status, code = http.StatusBadRequest, "bad_json"
	case errors.Is(err, disputes.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, disputes.ErrTooLate):
		status, code = http.StatusConflict, "too_late"
	case errors.Is(err, disputes.ErrAlreadySent):
		status, code = http.StatusConflict, "already_sent"
	default:
		// Our own trouble. The text can hold table names or addresses, so it goes
		// to our log and not to the client.
		log.Printf("disputes: %v", err)
		err = errors.New("something went wrong on our side")
	}
	writeJSON(w, status, apiError{Code: code, Message: err.Error()})
}
