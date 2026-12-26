// Package actions is the same screen as package form, with a call for each thing
// that people do. The rule sits on the dispute, as it does in chapter 1.
package actions

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"measure/web"
)

// A Dispute is what the screen shows. Nobody sends one back.
type Dispute struct {
	ID            string    `json:"id"`
	MerchantID    string    `json:"merchant_id"`
	AmountCents   int64     `json:"amount_cents"`
	Status        string    `json:"status"`
	EvidenceDueAt time.Time `json:"evidence_due_at"`
	Evidence      string    `json:"evidence"`
	Note          string    `json:"note"` // for the disputes team
}

var (
	errAlreadySent = errors.New("evidence was already sent for this dispute")
	errTooLate     = errors.New("the time to send evidence is over")
	errNoText      = errors.New("the evidence is empty")
)

// SendEvidence records the merchant's evidence. A refusal changes nothing.
func (d *Dispute) SendEvidence(text string, now time.Time) error {
	if d.Status == "evidence_sent" {
		return errAlreadySent
	}
	if !now.Before(d.EvidenceDueAt) {
		return errTooLate
	}
	if strings.TrimSpace(text) == "" {
		return errNoText
	}
	d.Evidence = text
	d.Status = "evidence_sent"
	return nil
}

type desk struct {
	now  func() time.Time
	mu   sync.Mutex // guards byID
	byID map[string]Dispute
}

// New returns a server that holds d.
func New(d Dispute, now func() time.Time) http.Handler {
	s := &desk{now: now, byID: map[string]Dispute{d.ID: d}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /disputes/{id}", s.get)
	mux.HandleFunc("POST /disputes/{id}/evidence", s.sendEvidence)
	mux.HandleFunc("PUT /disputes/{id}/note", s.saveNote)
	return mux
}

func (s *desk) get(w http.ResponseWriter, r *http.Request) {
	s.update(w, r, func(*Dispute) error { return nil }) // changes nothing
}

func (s *desk) sendEvidence(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if web.Read(w, r, &in) {
		s.update(w, r, func(d *Dispute) error { return d.SendEvidence(in.Text, s.now()) })
	}
}

// saveNote is a plain form for the one field that no rule talks about.
func (s *desk) saveNote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if web.Read(w, r, &in) {
		s.update(w, r, func(d *Dispute) error { d.Note = in.Note; return nil })
	}
}

// update changes the stored dispute, or answers with the refusal.
func (s *desk) update(w http.ResponseWriter, r *http.Request, change func(*Dispute) error) {
	s.mu.Lock()
	d, ok := s.byID[r.PathValue("id")]
	var err error
	if ok {
		if err = change(&d); err == nil {
			s.byID[d.ID] = d
		}
	}
	s.mu.Unlock()
	switch {
	case !ok:
		web.Refuse(w, http.StatusNotFound, "not_found", "there is no dispute with this id")
	case err != nil:
		web.Refuse(w, http.StatusConflict, "refused", err.Error())
	default:
		web.Write(w, http.StatusOK, d)
	}
}
