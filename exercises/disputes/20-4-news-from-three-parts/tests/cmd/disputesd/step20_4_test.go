package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"meridian/api"
	"meridian/internal/board"
	"meridian/internal/messaging/natstest"
	"meridian/internal/network/fakenet"
	"meridian/internal/pgtest"
)

// page asks this service for /board, or a part of it, as somebody with this token.
func (s *service) page(t *testing.T, path, token string) (int, string) {
	t.Helper()
	url := strings.TrimSuffix(s.staff.ClientInterface.(*api.Client).Server, "/") + path
	r, err := http.NewRequestWithContext(t.Context(), "GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	got, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer got.Body.Close()
	body, err := io.ReadAll(got.Body)
	if err != nil {
		t.Fatal(err)
	}
	return got.StatusCode, string(body)
}

// board returns what our staff see now, by the disputes' names.
func (s *service) board(t *testing.T) map[string]board.Row {
	t.Helper()
	code, body := s.page(t, "/board", staffToken)
	var rows []board.Row
	if err := json.Unmarshal([]byte(body), &rows); code != http.StatusOK || err != nil {
		t.Fatalf("GET /board: %d with %s", code, body)
	}
	all := map[string]board.Row{}
	for _, r := range rows {
		all[r.Dispute] = r
	}
	return all
}

func inShort(r board.Row) string {
	return strings.TrimSpace(fmt.Sprintf("%s, round %d, held %d, early %d, network has round %d. %s", r.Status, r.Round, r.HeldCents, r.EarlyCents, r.PassedOnRound, r.Needs))
}

// says waits until the board has this to say about a dispute.
func (s *service) says(t *testing.T, id, want string) {
	t.Helper()
	soon(t, func() error {
		r, ok := s.board(t)[id]
		if !ok {
			return fmt.Errorf("%s isn't on the board; want %q", id, want)
		}
		if got := inShort(r); got != want {
			return fmt.Errorf("the board says %q about %s; want %q", got, id, want)
		}
		return nil
	})
}

func TestBoard(t *testing.T) {
	t.Parallel()
	var s *service
	fake := fakenet.New(func() time.Time { return s.clock.now() })
	netSrv := httptest.NewServer(fake)
	t.Cleanup(netSrv.Close)
	s = startService(t, quickly, func(with *setup) {
		with.natsURL = natstest.Start(t).URL
		with.networkURL, with.networkKey, with.networkHTTP = netSrv.URL, "test-key", netSrv.Client()
		with.networkEvery, with.boardEvery = 50*time.Millisecond, 20*time.Millisecond
	})

	// Three parts tell something about D-1, and the board has it in one line.
	fake.Chargeback(fakenet.Example)
	s.says(t, "D-1", "needs_evidence, round 1, held 4250, early 0, network has round 0.")
	if d, r := s.read(t, "D-1"), s.board(t)["D-1"]; !r.DueAt.Equal(d.EvidenceDueAt) || r.Merchant != string(d.MerchantID) || r.AmountCents != d.AmountCents || r.Currency != string(d.Currency) {
		t.Errorf("the board says %+v; want the due time, the merchant and the amount of %+v", r, d)
	}
	s.answer(t, "D-1")
	s.says(t, "D-1", "evidence_sent, round 1, held 4250, early 0, network has round 1.")

	// Ana entered this one by hand, so nobody passes its evidence on. After an hour, the
	// board says so. No part of Meridian could know that alone.
	byHand := s.open(t).ID
	s.answer(t, byHand)
	s.credit(t, byHand, "F-301", 2000)
	s.says(t, byHand, "evidence_sent, round 1, held 4250, early 2000, network has round 0.")
	s.clock.set(s.clock.now().Add(time.Hour))
	s.says(t, byHand, "evidence_sent, round 1, held 4250, early 2000, network has round 0. the card network doesn't have the evidence")
	if _, body := s.page(t, "/board?needs", staffToken); !strings.Contains(body, byHand) || strings.Contains(body, `"D-1"`) {
		t.Errorf("GET /board?needs returned %s; want only %s, because nothing is wrong with D-1", body, byHand)
	}
	s.outcome(t, byHand, "won")
	s.says(t, byHand, "won, round 1, held 0, early 0, network has round 0.")

	given := s.open(t).ID
	if got, err := s.acme.AcceptDisputeWithResponse(t.Context(), given); err != nil || got.JSON200 == nil {
		t.Fatalf("giving up %s: %v, %s", given, err, said(got))
	}
	s.says(t, given, "accepted, round 1, held 0, early 0, network has round 0.")

	for token, want := range map[string]int{acmeToken: http.StatusForbidden, "": http.StatusUnauthorized, "guess": http.StatusUnauthorized} {
		if code, body := s.page(t, "/board", token); code != want || strings.Contains(body, "D-1") {
			t.Errorf("GET /board with the token %.5q: %d with %s; want %d and no dispute", token, code, body, want)
		}
	}
}

// The second round of a dispute, and a new edition of the board while the program goes on.
func TestNewEditionOfTheBoard(t *testing.T) {
	t.Parallel()
	broker, database := natstest.Start(t), pgtest.URL(t)
	with := func(edition int) func(*setup) {
		return func(with *setup) {
			with.natsURL, with.databaseURL = broker.URL, database
			with.boardEdition, with.boardEvery = edition, 20*time.Millisecond
		}
	}
	var before map[string]board.Row
	t.Run("the old program", func(t *testing.T) {
		s := startService(t, quickly, with(1))
		s.database = database
		for range 3 {
			s.open(t)
		}
		s.answer(t, "D-1")
		s.outcome(t, "D-1", "won")
		s.again(t, "D-1")
		s.answer(t, "D-2")
		s.says(t, "D-1", "needs_evidence, round 2, held 4250, early 0, network has round 0.")
		s.says(t, "D-2", "evidence_sent, round 1, held 4250, early 0, network has round 0.")
		s.says(t, "D-3", "needs_evidence, round 1, held 4250, early 0, network has round 0.")
		before = s.board(t)
	})
	if t.Failed() {
		return
	}
	s := startService(t, quickly, with(2))
	s.database = database
	overview := board.New(s.books(t).pool)
	shown := func() int {
		t.Helper()
		e, err := overview.Shown(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	soon(t, func() error {
		for id, was := range before {
			if is := s.board(t)[id]; inShort(is) != inShort(was) {
				t.Fatalf("while edition 2 was made, the board said %q about %s; want %q, as before", inShort(is), id, inShort(was))
			}
		}
		if e := shown(); e != 2 {
			return fmt.Errorf("edition %d is shown; want 2, which was made from the news in the broker", e)
		}
		return nil
	})
	s.answer(t, "D-3")
	s.says(t, "D-3", "evidence_sent, round 1, held 4250, early 0, network has round 0.")
}
