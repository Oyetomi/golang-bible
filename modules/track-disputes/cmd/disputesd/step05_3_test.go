package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/api"
)

func TestService(t *testing.T) {
	const delivered = "courier record: delivered 20 February, signed for"

	t.Run("a dispute is opened, read, and answered in time, and all of that is kept", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		opened := s.open(t)
		if opened.Status != "needs_evidence" || opened.Version != 1 {
			t.Errorf("a new dispute has the status %q and version %d; want needs_evidence and 1", opened.Status, opened.Version)
		}
		s.clock.set(opened.EvidenceDueAt.Add(-time.Second))
		sent, err := s.acme.SendEvidenceWithResponse(t.Context(), opened.ID, api.Evidence{Text: delivered})
		if err != nil {
			t.Fatal(err)
		}
		if sent.JSON200 == nil {
			t.Fatalf("Acme sent evidence one second before it was due, and %s; want 200", said(sent))
		}
		kept := s.read(t, opened.ID)
		evidence := "(none)"
		if kept.Evidence != nil {
			evidence = *kept.Evidence
		}
		if evidence != delivered || kept.Status != "evidence_sent" || kept.Version != 2 {
			t.Errorf("after that, %s has the status %q, version %d and the evidence %q; want evidence_sent, 2 and the text that Acme sent", kept.ID, kept.Status, kept.Version, evidence)
		}
		if kept.PaymentID != "P-88" || kept.AmountCents != 4250 || !kept.OpenedAt.Equal(opened.OpenedAt) || !kept.EvidenceDueAt.Equal(opened.EvidenceDueAt) {
			t.Errorf("a dispute that was opened as\n%+v\nlater came back as\n%+v", opened, kept)
		}
	})
	t.Run("a service goes by the clock of its settings, and not by the one of this computer", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		now := time.Date(2031, time.May, 2, 15, 4, 5, 0, time.UTC)
		s.clock.set(now)
		if d := s.open(t); !d.OpenedAt.Equal(now) {
			t.Errorf("the clock of this service says %v, and a dispute was opened at %v; want the same", now, d.OpenedAt)
		}
	})
	t.Run("a service writes to the log of its settings", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		s.open(t)
		if text := s.log.String(); !strings.Contains(text, "disputes are on http://") || !strings.Contains(text, "Postgres") {
			t.Errorf("the log that this service was given says %q; want lines that say where it answers and where disputes are kept", text)
		}
	})
	t.Run("our own trouble is one line in the log of the service that had it, and the caller has its number", func(t *testing.T) {
		t.Parallel()
		sick, healthy := startService(t), startService(t)
		sick.open(t)
		healthy.open(t)
		conn := connect(t, sick)
		if _, err := conn.Exec(t.Context(), "ALTER TABLE disputes RENAME TO moved"); err != nil {
			t.Fatal(err)
		}
		got, err := sick.acme.GetDisputeWithResponse(t.Context(), "D-1")
		if err != nil {
			t.Fatal(err)
		}
		if got.JSON500 == nil || got.JSON500.Code != "internal" || strings.Contains(string(got.Body), "relation") {
			t.Fatalf("the table is gone, and %s; want 500 with the code internal, and nothing about a table", said(got))
		}
		number := got.JSON500.Message[strings.LastIndex(got.JSON500.Message, " ")+1:]
		var lines []string
		for line := range strings.Lines(sick.log.String()) {
			if strings.Contains(line, number) {
				lines = append(lines, line)
			}
		}
		if len(lines) != 1 || !strings.Contains(lines[0], "GET /disputes/D-1") || !strings.Contains(lines[0], `relation \"disputes\" does not exist`) {
			t.Errorf("the caller was told the number %s, and our log has these lines with it: %q; want one, with the call and the words of Postgres", number, lines)
		}
		if text := healthy.log.String(); strings.Contains(text, "ERROR") {
			t.Errorf("the other service was fine, and its log says\n%s", text)
		}
	})
	t.Run("another merchant's dispute isn't there", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		d := s.open(t)
		read, err := s.harbour.GetDisputeWithResponse(t.Context(), d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if read.JSON404 == nil {
			t.Errorf("M-9 asked for a dispute of M-4, and %s; want 404", said(read))
		}
		gaveUp, err := s.harbour.AcceptDisputeWithResponse(t.Context(), d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if gaveUp.JSON404 == nil || s.read(t, d.ID).Status != "needs_evidence" {
			t.Errorf("M-9 wanted to give up a dispute of M-4, and %s; want 404 and no change", said(gaveUp))
		}
	})
	t.Run("whoever meets somebody else at the same dispute is told to try again, and then it works", func(t *testing.T) {
		t.Parallel()
		s := startService(t, func(with *setup) { with.databaseURL += "&lock_timeout=100ms" })
		d := s.open(t)
		other, err := connect(t, s).Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := other.Exec(t.Context(), "SELECT * FROM disputes WHERE id = $1 FOR UPDATE", d.ID); err != nil {
			t.Fatal(err)
		}
		send := func() *api.SendEvidenceResponse {
			got, err := s.acme.SendEvidenceWithResponse(t.Context(), d.ID, api.Evidence{Text: delivered})
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		if got := send(); got.JSON409 == nil || got.JSON409.Code != "busy" {
			t.Errorf("somebody else was changing %s, and %s; want 409 with the code busy", d.ID, said(got))
		}
		if err := other.Rollback(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := send(); got.StatusCode() != http.StatusOK {
			t.Errorf("%s was free again, and %s; want 200", d.ID, said(got))
		}
	})
}

// connect returns a connection to the database of a service, past the service.
func connect(t *testing.T, s *service) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), s.database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}
