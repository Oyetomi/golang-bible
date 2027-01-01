package sourced

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/pgtest"
)

func TestAppend(t *testing.T) {
	t.Run("a dispute comes back from the table as it was", func(t *testing.T) {
		s, _ := newStore(t, opened)
		if err := s.Append(t.Context(), "D-17", 0, "test", d17...); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Load(t.Context(), "D-17"); got != Rebuild(Dispute{}, d17...) || err != nil {
			t.Errorf("Load returned %+v and the error %v; want %+v", got, err, Rebuild(Dispute{}, d17...))
		}
		if got, err := s.Load(t.Context(), "D-99"); got != (Dispute{}) || err != nil {
			t.Errorf("Load of an unknown id returned %+v and the error %v; want an empty dispute and no error", got, err)
		}
	})
	t.Run("whoever decided on an old version hears that there was a conflict", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "network", d17[0]))
		must(t, s.Append(t.Context(), "D-17", 1, "ana", EvidenceSent{"courier record"}))
		err := s.Append(t.Context(), "D-17", 1, "ben", EvidenceSent{"photo"})
		if !errors.Is(err, ErrConflict) {
			t.Errorf("the list has 2 events, and Append with expected = 1 returned the error %v; want ErrConflict", err)
		}
		wantList(t, s, "D-17", "dispute_opened", "evidence_sent")
	})
	t.Run("of two events for a stale version, none is kept", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "network", d17[0]))
		must(t, s.Append(t.Context(), "D-17", 1, "farah", EarlyCreditGiven{usd(2000)}))
		_ = s.Append(t.Context(), "D-17", 1, "ben", EvidenceSent{"photo"}, DisputeWon{})
		wantList(t, s, "D-17", "dispute_opened", "early_credit_given")
	})
	t.Run("two people send evidence at the same moment: one wins, and the other hears why not", func(t *testing.T) {
		s, _ := newStore(t, opened)
		for _, id := range []disputes.ID{"D-1", "D-2", "D-3", "D-4", "D-5", "D-6", "D-7", "D-8", "D-9", "D-10"} {
			must(t, s.Append(t.Context(), id, 0, "network", d17[0]))
			var wg sync.WaitGroup
			errs := make([]error, 2)
			start := make(chan struct{})
			for i, who := range []string{"ana", "ben"} {
				wg.Go(func() {
					<-start
					_, errs[i] = s.Handle(context.Background(), id, who, SendEvidence{who + "'s file"})
				})
			}
			close(start)
			wg.Wait()
			slices.SortFunc(errs, func(a, b error) int { return strings.Compare(text(a), text(b)) })
			if !errors.Is(errs[0], ErrAlreadySent) || errs[1] != nil {
				t.Errorf("%s: the two answers are %q and %q; want one that says it was already sent, and one without an error", id, text(errs[0]), text(errs[1]))
			}
			wantList(t, s, id, "dispute_opened", "evidence_sent")
			if t.Failed() {
				break // the others would say the same
			}
		}
	})
}

// These tests write to the table directly, the way another program or a person with
// psql would. D-17 has two events, and D-18 has none.
func TestTable(t *testing.T) {
	const insert = `
		INSERT INTO dispute_events (dispute_id, version, name, form, data, who, at)
		VALUES ($1, $2, $3, 1, '{}', 'psql', now())`

	for _, tc := range []struct {
		rule    string
		id      disputes.ID
		version int
		name    string
		fine    bool
	}{
		{"an event in the next place is welcome", "D-17", 3, "dispute_won", true},
		{"two events can't have the same place", "D-17", 2, "dispute_won", false},
		{"a list has no gaps", "D-17", 4, "dispute_won", false},
		{"a dispute is opened once", "D-17", 3, "dispute_opened", false},
		{"nothing comes before dispute_opened", "D-18", 1, "dispute_won", false},
		{"there's no place before the first", "D-18", 0, "dispute_won", false},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			s, pool := newStore(t, opened)
			must(t, s.Append(t.Context(), "D-17", 0, "network", d17[0], d17[1]))
			_, err := pool.Exec(t.Context(), insert, tc.id, tc.version, tc.name)
			switch {
			case tc.fine && err != nil:
				t.Errorf("the table refused %s in place %d of %s: %v", tc.name, tc.version, tc.id, err)
			case !tc.fine && err == nil:
				t.Errorf("the table took %s in place %d of %s; want an error", tc.name, tc.version, tc.id)
			}
		})
	}
	for rule, sql := range map[string]string{
		"an event can't be changed":    `UPDATE dispute_events SET at = now() WHERE dispute_id = 'D-17' AND version = 2`,
		"an event can't be taken away": `DELETE FROM dispute_events WHERE dispute_id = 'D-17' AND version = 2`,
	} {
		t.Run(rule, func(t *testing.T) {
			s, pool := newStore(t, opened)
			must(t, s.Append(t.Context(), "D-17", 0, "network", d17[0], d17[1]))
			if _, err := pool.Exec(t.Context(), sql); err == nil {
				t.Errorf("the table took this; want an error: %s", sql)
			}
		})
	}
}

// Nobody writes form 1 of dispute_opened any more. The rows that have it stay.
func TestOldForm(t *testing.T) {
	t.Run("an old dispute is due 7 days after it was opened, as it always was", func(t *testing.T) {
		s, pool := newStore(t, opened)
		_, err := pool.Exec(t.Context(), `
			INSERT INTO dispute_events (dispute_id, version, name, form, data, who, at)
			VALUES ('D-3', 1, 'dispute_opened', 1, $1, 'network', $2)`,
			`{"merchant_id": "M-4", "payment_id": "P-12", "amount_cents": 900, "currency": "USD", "reason": "charged_twice"}`,
			opened)
		must(t, err)
		d, err := s.Load(t.Context(), "D-3")
		must(t, err)
		if !d.EvidenceDueAt.Equal(due) || d.Merchant != "M-4" || d.Amount != usd(900) {
			t.Errorf("Load of an event in form 1 returned %+v; want merchant M-4, 900 cents, and evidence due at %v", d, due)
		}
	})
}

func newStore(t *testing.T, now time.Time) (*Store, *pgxpool.Pool) {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := Create(t.Context(), pool); err != nil {
		t.Fatalf("Create returned the error %v", err)
	}
	return New(pool, func() time.Time { return now }), pool
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantList(t *testing.T, s *Store, id disputes.ID, want ...string) {
	t.Helper()
	all, err := s.History(t.Context(), id)
	must(t, err)
	got := []string{}
	for _, r := range all {
		got = append(got, r.Event.name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("the list of %s is %v; want %v", id, got, want)
	}
}
