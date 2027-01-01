// Package httpapi serves the contract in api/openapi.yaml: HTTP and JSON outside,
// the disputes application inside.
package httpapi

import (
	"log/slog"
	"net/http"

	"meridian/api"
	"meridian/internal/disputes"
)

type server struct {
	app      *disputes.App
	tokens   Tokens
	log      *slog.Logger
	onRefuse func(kind disputes.Kind, code string)
}

// Option configures optional HTTP API hooks without breaking existing callers.
type Option func(*server)

// WithRefuseCount registers a callback invoked on every refused or failed HTTP call,
// carrying the domain kind and wire error code (never a dispute or merchant ID).
func WithRefuseCount(fn func(kind disputes.Kind, code string)) Option {
	return func(s *server) { s.onRefuse = fn }
}

// When the contract has a call that server doesn't, this line stops compiling.
var _ api.ServerInterface = server{}

// New returns the whole API as one handler backed directly by service.
func New(service *disputes.Service, tokens Tokens, log *slog.Logger) http.Handler {
	return NewApp(disputes.NewApp(service, disputes.AppOptions{}), tokens, log)
}

// NewApp returns the whole API backed by a decorated CQRS App.
func NewApp(app *disputes.App, tokens Tokens, log *slog.Logger, opts ...Option) http.Handler {
	s := server{app: app, tokens: tokens, log: log}
	for _, opt := range opts {
		if opt != nil {
			opt(&s)
		}
	}
	return api.HandlerWithOptions(s, api.StdHTTPServerOptions{
		ErrorHandlerFunc: s.badParam,
	})
}

// badParam turns query or path parameter binding errors into our JSON error shape
// instead of oapi-codegen's plain-text 400. Unauthenticated callers still get 401.
func (s server) badParam(w http.ResponseWriter, r *http.Request, err error) {
	if _, aerr := s.tokens.caller(r); aerr != nil {
		s.refuse(w, r, aerr)
		return
	}
	s.refuse(w, r, &disputes.Error{
		Kind: kindUnreadable,
		Code: "bad_query",
		Text: "a query parameter could not be read: " + err.Error(),
	})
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
	d, err := s.app.Open.Handle(r.Context(), disputes.OpenDisputeCmd{Caller: caller, Details: detailsFrom(in)})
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
	d, err := s.app.Get.Handle(r.Context(), disputes.GetDisputeQuery{Caller: caller, ID: disputes.ID(id)})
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
	d, err := s.app.SendEvidence.Handle(r.Context(), disputes.SendEvidenceCmd{Caller: caller, ID: disputes.ID(id), Text: in.Text})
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
	d, err := s.app.Accept.Handle(r.Context(), disputes.AcceptDisputeCmd{Caller: caller, ID: disputes.ID(id)})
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
	d, err := s.app.RecordOutcome.Handle(r.Context(), disputes.RecordOutcomeCmd{Caller: caller, ID: disputes.ID(id), Outcome: in.Outcome})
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
	d, err := s.app.OpenSecondRound.Handle(r.Context(), disputes.OpenSecondRoundCmd{Caller: caller, ID: disputes.ID(id), OpenedAt: in.OpenedAt})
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
	d, err := s.app.GiveEarlyCredit.Handle(r.Context(), disputes.GiveEarlyCreditCmd{
		Caller: caller, ID: disputes.ID(id), Credit: creditFrom(in), SeenVersion: in.SeenVersion,
	})
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAPI(caller, d))
}
