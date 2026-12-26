package main

import (
	"testing"
	"time"

	"meridian/api"
)

func TestLateEvidence(t *testing.T) {
	t.Parallel()
	checkLateEvidence(t, startService(t))
}

// checkLateEvidence checks what a merchant gets who sends evidence too late. It's
// apart from the test, so that it can also be run against a service that is broken.
func checkLateEvidence(t testing.TB, s *service) {
	d := s.open(t)
	s.clock.set(d.EvidenceDueAt.Add(24 * time.Hour))
	got, err := s.acme.SendEvidenceWithResponse(t.Context(), d.ID, api.Evidence{Text: "courier record"})
	if err != nil {
		t.Fatal(err)
	}
	if got.StatusCode() == 200 {
		t.Error("late evidence was accepted")
	}
}
