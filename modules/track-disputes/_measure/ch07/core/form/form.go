// Package form shows what NOT to do: the hard part of the business as a record
// that people edit. The 7-day rule is in here, in the one place that saves.
package form

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"measure/web"
)

// A Dispute is what the screen shows, and what it sends back.
type Dispute struct {
	ID            string    `json:"id"`
	MerchantID    string    `json:"merchant_id"`
	AmountCents   int64     `json:"amount_cents"`
	Status        string    `json:"status"`
	EvidenceDueAt time.Time `json:"evidence_due_at"`
	Evidence      string    `json:"evidence"`
	Note          string    `json:"note"` // for the disputes team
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
	mux.HandleFunc("PUT /disputes/{id}", s.save)
	return mux
}

func (s *desk) get(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	d, ok := s.byID[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		web.Refuse(w, http.StatusNotFound, "not_found", "there is no dispute with this id")
		return
	}
	web.Write(w, http.StatusOK, d)
}

// save puts the form in the place of the stored dispute.
func (s *desk) save(w http.ResponseWriter, r *http.Request) {
	var in Dispute
	if !web.Read(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.MerchantID) == "" || in.AmountCents <= 0 {
		web.Refuse(w, http.StatusUnprocessableEntity, "validation_failed", "a dispute has a merchant and an amount above zero")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.byID[r.PathValue("id")]
	if !ok {
		web.Refuse(w, http.StatusNotFound, "not_found", "there is no dispute with this id")
		return
	}
	// The 7-day rule: evidence counts only before the due moment.
	if in.Evidence != old.Evidence && !s.now().Before(old.EvidenceDueAt) {
		web.Refuse(w, http.StatusConflict, "too_late", "the time to send evidence is over")
		return
	}
	in.ID = old.ID
	s.byID[in.ID] = in
	web.Write(w, http.StatusOK, in)
}
