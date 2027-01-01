// Package faketax is a stand-in for the tax service, for tests and for trying things out.
// A stand-in is only worth something as long as it behaves like the real one. That's why
// the contract in package tax is checked against both.
package faketax

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// A Service answers like the tax service.
type Service struct {
	mu     sync.Mutex
	rates  map[string]string
	broken func(w http.ResponseWriter, r *http.Request) bool
	asked  int
}

// New returns a service that knows these places, such as "OR": "19".
func New(rates map[string]string) *Service { return &Service{rates: rates} }

// Break makes the service misbehave. When f returns true, it has given the answer.
func (s *Service) Break(f func(w http.ResponseWriter, r *http.Request) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broken = f
}

// Asked returns how many questions have arrived.
func (s *Service) Asked() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

// ServeHTTP answers GET /rate?place=OR&day=2027-03-31.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.asked++
	broken, percent := s.broken, s.rates[r.FormValue("place")]
	s.mu.Unlock()
	if broken != nil && broken(w, r) {
		return
	}
	if _, err := time.Parse(time.DateOnly, r.FormValue("day")); err != nil {
		http.Error(w, `{"error":"bad_day"}`, http.StatusBadRequest)
		return
	}
	if percent == "" {
		http.Error(w, `{"error":"unknown_place"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"place":%q,"percent":%q}`, r.FormValue("place"), percent)
}
