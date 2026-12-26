// Package httpapi serves the contract in api/openapi.yaml: HTTP and JSON outside,
// the disputes service inside.
package httpapi

import (
	"log/slog"
	"net/http"

	"meridian/api"
	"meridian/internal/disputes"
)

type server struct {
	service *disputes.Service
	tokens  Tokens
	log     *slog.Logger
}

// When the contract has a call that server doesn't, this line stops compiling.
var _ api.ServerInterface = server{}

// New returns the whole API as one handler. The routes come from the contract.
// Every call but Health first asks who is calling. What goes wrong on our own side
// is written to log.
func New(service *disputes.Service, tokens Tokens, log *slog.Logger) http.Handler {
	return api.Handler(server{service, tokens, log})
}

// Health lets a monitor see that the program is alive.
func (s server) Health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (s server) OpenDispute(w http.ResponseWriter, r *http.Request) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	var in api.NewDispute
	if err := readJSON(w, r, &in); err != nil {
		s.refuse(w, r, err)
		return
	}
	d, err := s.service.Open(r.Context(), caller, detailsFrom(in))
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAPI(caller, d))
}

func (s server) GetDispute(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	d, err := s.service.Get(r.Context(), caller, disputes.ID(id))
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(caller, d))
}

func (s server) SendEvidence(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	var in api.Evidence
	if err := readJSON(w, r, &in); err != nil {
		s.refuse(w, r, err)
		return
	}
	d, err := s.service.SendEvidence(r.Context(), caller, disputes.ID(id), in.Text)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(caller, d))
}

func (s server) AcceptDispute(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	d, err := s.service.Accept(r.Context(), caller, disputes.ID(id))
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(caller, d))
}

func (s server) RecordOutcome(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	var in api.Outcome
	if err := readJSON(w, r, &in); err != nil {
		s.refuse(w, r, err)
		return
	}
	d, err := s.service.RecordOutcome(r.Context(), caller, disputes.ID(id), in.Outcome)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(caller, d))
}

func (s server) OpenSecondRound(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	var in api.SecondRound
	if err := readJSON(w, r, &in); err != nil {
		s.refuse(w, r, err)
		return
	}
	d, err := s.service.OpenSecondRound(r.Context(), caller, disputes.ID(id), in.OpenedAt)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(caller, d))
}

func (s server) GiveEarlyCredit(w http.ResponseWriter, r *http.Request, id string) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	var in api.NewEarlyCredit
	if err := readJSON(w, r, &in); err != nil {
		s.refuse(w, r, err)
		return
	}
	d, err := s.service.GiveEarlyCredit(r.Context(), caller, disputes.ID(id), creditFrom(in), in.SeenVersion)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(caller, d))
}
