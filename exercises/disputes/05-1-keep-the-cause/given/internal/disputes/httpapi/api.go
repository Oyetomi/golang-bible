// Package httpapi serves the contract in api/openapi.yaml: HTTP and JSON outside,
// the disputes service inside.
package httpapi

import (
	"net/http"

	"meridian/api"
	"meridian/internal/disputes"
)

type server struct {
	service *disputes.Service
	tokens  Tokens
}

// When the contract has a call that server doesn't, this line stops compiling.
var _ api.ServerInterface = server{}

// New returns the whole API as one handler. The routes come from the contract.
// Every call but Health first asks who is calling.
func New(service *disputes.Service, tokens Tokens) http.Handler {
	return api.Handler(server{service, tokens})
}

// Health lets a monitor see that the program is alive.
func (s server) Health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (s server) OpenDispute(w http.ResponseWriter, r *http.Request) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		refuse(w, err)
		return
	}
	var in api.NewDispute
	if err := readJSON(w, r, &in); err != nil {
		refuse(w, err)
		return
	}
	d, err := s.service.Open(r.Context(), caller, detailsFrom(in))
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAPI(d))
}

func (s server) GetDispute(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		refuse(w, err)
		return
	}
	d, err := s.service.Get(r.Context(), caller, id)
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(d))
}

func (s server) SendEvidence(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		refuse(w, err)
		return
	}
	var in api.Evidence
	if err := readJSON(w, r, &in); err != nil {
		refuse(w, err)
		return
	}
	d, err := s.service.SendEvidence(r.Context(), caller, id, in.Text)
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(d))
}

func (s server) AcceptDispute(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		refuse(w, err)
		return
	}
	d, err := s.service.Accept(r.Context(), caller, id)
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(d))
}
