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
	inTime, late := s.open(t), s.open(t)
	send := func(id string) *api.SendEvidenceResponse {
		t.Helper()
		got, err := s.acme.SendEvidenceWithResponse(t.Context(), id, api.Evidence{Text: "courier record"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	// Without this, a service that refuses everybody would pass.
	s.clock.set(inTime.EvidenceDueAt.Add(-time.Second))
	if got := send(inTime.ID); got.JSON200 == nil {
		t.Errorf("evidence came one second before it was due, and %s; want 200", said(got))
	}

	s.clock.set(late.EvidenceDueAt)
	if got := send(late.ID); got.JSON409 == nil || got.JSON409.Code != "too_late" {
		t.Errorf("evidence came at the moment when it was due, and %s; want 409 with the code too_late", said(got))
	}
	// A refusal that changes something is worse than none.
	if now := s.read(t, late.ID); now.Status != late.Status || now.Evidence != nil || now.Version != late.Version {
		t.Errorf("evidence for %s was refused. Before that it had the status %q and version %d, and now %q and %d; want no change", late.ID, late.Status, late.Version, now.Status, now.Version)
	}
}
