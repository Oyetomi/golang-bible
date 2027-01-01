package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/api"
	"meridian/internal/ledger"
	"meridian/internal/notify/notifytest"
)

// These tests join everything: the service over HTTP, its books, and its letters.

func TestBooks(t *testing.T) {
	t.Run("D-17 with an early credit, a win, a second round and a loss: the books follow", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		books := s.books(t)
		d := s.open(t)
		books.want("when it's opened", "held/M-4 -42.50 USD", "merchant/M-4 42.50 USD")
		s.credit(t, d.ID, "F-301", 2000)
		books.want("after $20.00 early", "early/M-4 20.00 USD", "held/M-4 -42.50 USD", "merchant/M-4 22.50 USD")
		s.answer(t, d.ID)
		books.want("after the evidence, which moves no money", "early/M-4 20.00 USD", "held/M-4 -42.50 USD", "merchant/M-4 22.50 USD")
		s.outcome(t, d.ID, "won")
		books.want("after the win, everything is where it was")
		s.again(t, d.ID)
		books.want("when the second round opens", "held/M-4 -42.50 USD", "merchant/M-4 42.50 USD")
		s.credit(t, d.ID, "F-302", 1000)
		s.answer(t, d.ID)
		s.outcome(t, d.ID, "lost")
		books.want("after the loss, with $10.00 given early in round 2", "merchant/M-4 42.50 USD", "network -42.50 USD")
	})
	t.Run("a merchant who gives up pays the same as one who loses", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		d := s.open(t)
		if got, err := s.acme.AcceptDisputeWithResponse(t.Context(), d.ID); err != nil || got.JSON200 == nil {
			t.Fatalf("accepting %s: %v, %s; want 200", d.ID, err, said(got))
		}
		s.books(t).want("after Acme gave up", "merchant/M-4 42.50 USD", "network -42.50 USD")
	})
	t.Run("when the books can't be written, there's no dispute", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		s.open(t)
		books := s.books(t)
		if _, err := books.pool.Exec(t.Context(), `ALTER TABLE ledger_lines ADD CONSTRAINT full_up CHECK (false) NOT VALID`); err != nil {
			t.Fatal(err)
		}
		got, err := s.staff.OpenDisputeWithResponse(t.Context(), api.NewDispute{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received"})
		if err != nil {
			t.Fatal(err)
		}
		if got.StatusCode() != 500 {
			t.Errorf("the ledger takes nothing, and opening a dispute: %s; want 500", said(got))
		}
		if there, err := s.staff.GetDisputeWithResponse(t.Context(), "D-2"); err != nil || there.StatusCode() != 404 {
			t.Errorf("the hold couldn't be booked, and looking for D-2: %v, %s; want 404", err, said(there))
		}
		books.want("after that, there's the hold for D-1 alone", "held/M-4 -42.50 USD", "merchant/M-4 42.50 USD")
	})
	t.Run("a dispute from before there was a ledger gets its hold with its next change", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		books := s.books(t)
		d := s.open(t)
		for _, sql := range []string{
			`ALTER TABLE ledger_lines DISABLE TRIGGER USER`, `ALTER TABLE ledger_entries DISABLE TRIGGER USER`,
			`DELETE FROM ledger_lines`, `DELETE FROM ledger_entries`,
			`ALTER TABLE ledger_lines ENABLE TRIGGER USER`, `ALTER TABLE ledger_entries ENABLE TRIGGER USER`,
		} {
			if _, err := books.pool.Exec(t.Context(), sql); err != nil {
				t.Fatal(err)
			}
		}
		s.answer(t, d.ID)
		books.want("after the evidence", "held/M-4 -42.50 USD", "merchant/M-4 42.50 USD")
		s.outcome(t, d.ID, "lost")
		books.want("after the loss", "merchant/M-4 42.50 USD", "network -42.50 USD")
	})
}

func TestLetters(t *testing.T) {
	for _, tc := range []struct {
		name string
		with func(*setup)
	}{{"Postgres", func(*setup) {}}, {"memory", func(with *setup) { with.databaseURL = "" }}} {
		t.Run("with "+tc.name+", Acme hears of each round and of each outcome", func(t *testing.T) {
			t.Parallel()
			var box notifytest.Mailbox
			s := startService(t, tc.with, func(with *setup) { with.mail = &box })
			// Each letter has to arrive before the story goes on. A letter that asks for
			// evidence isn't sent any more once the evidence is there.
			var want []string
			hears := func(id, what string) {
				t.Helper()
				want = append(want, "M-4 Dispute "+id+": "+what)
				soon(t, func() error {
					var got []string
					for _, l := range box.Letters() {
						subject, _, _ := strings.Cut(l.Subject, " before")
						got = append(got, l.Merchant+" "+subject)
					}
					if !slices.Equal(got, want) {
						return fmt.Errorf("the letters are\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
					}
					return nil
				})
			}
			d := s.open(t)
			hears(d.ID, "answer")
			s.credit(t, d.ID, "F-301", 2000)
			s.answer(t, d.ID)
			s.outcome(t, d.ID, "won")
			hears(d.ID, "won")
			s.again(t, d.ID)
			hears(d.ID, "answer")
			s.answer(t, d.ID)
			s.outcome(t, d.ID, "lost")
			hears(d.ID, "lost")
		})
	}
	t.Run("when the mail is down, the dispute is kept all the same, and our log says so", func(t *testing.T) {
		t.Parallel()
		var box notifytest.Mailbox
		box.Break(errors.New("the mail is down"))
		s := startService(t, func(with *setup) { with.mail = &box })
		d := s.open(t)
		if now := s.read(t, d.ID); now.Status != "needs_evidence" {
			t.Errorf("the letter failed, and the dispute has the status %q; want needs_evidence", now.Status)
		}
		s.books(t).want("without the letter", "held/M-4 -42.50 USD", "merchant/M-4 42.50 USD")
		soon(t, func() error {
			text := s.log.String()
			if !strings.Contains(text, "message failed") || !strings.Contains(text, d.ID) {
				return fmt.Errorf("a letter failed, and the log says\n%s\nwant a line about message failed with %s", text, d.ID)
			}
			return nil
		})
	})
}

// books looks into the ledger of a service.
type books struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func (s *service) books(t *testing.T) books {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), s.database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return books{t, pool}
}

// want compares every account that isn't zero, in the order of their names.
func (b books) want(when string, want ...string) {
	b.t.Helper()
	balances, err := ledger.Balances(b.t.Context(), b.pool)
	if err != nil {
		b.t.Fatal(err)
	}
	var got []string
	for _, a := range balances {
		if a.Amount.Minor() != 0 {
			got = append(got, a.Account+" "+a.Amount.String())
		}
	}
	if !slices.Equal(got, want) {
		b.t.Errorf("%s, the books say\n  %s\nwant\n  %s", when, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func (s *service) credit(t *testing.T, id, number string, cents int64) {
	t.Helper()
	got, err := s.staff.GiveEarlyCreditWithResponse(t.Context(), id, api.NewEarlyCredit{ID: number, AmountCents: cents, Currency: "USD"})
	if err != nil || got.JSON200 == nil {
		t.Fatalf("giving %s early for %s: %v, %s; want 200", number, id, err, said(got))
	}
}

func (s *service) answer(t *testing.T, id string) {
	t.Helper()
	got, err := s.acme.SendEvidenceWithResponse(t.Context(), id, api.Evidence{Text: "courier record"})
	if err != nil || got.JSON200 == nil {
		t.Fatalf("sending evidence for %s: %v, %s; want 200", id, err, said(got))
	}
}

func (s *service) outcome(t *testing.T, id string, outcome string) {
	t.Helper()
	got, err := s.staff.RecordOutcomeWithResponse(t.Context(), id, api.Outcome{Outcome: outcome})
	if err != nil || got.JSON200 == nil {
		t.Fatalf("recording that %s was %s: %v, %s; want 200", id, outcome, err, said(got))
	}
}

// again opens the second round, an hour later.
func (s *service) again(t *testing.T, id string) {
	t.Helper()
	at := s.clock.now().Add(time.Hour)
	s.clock.set(at)
	got, err := s.staff.OpenSecondRoundWithResponse(t.Context(), id, api.SecondRound{OpenedAt: at})
	if err != nil || got.JSON200 == nil {
		t.Fatalf("opening a second round for %s: %v, %s; want 200", id, err, said(got))
	}
}
