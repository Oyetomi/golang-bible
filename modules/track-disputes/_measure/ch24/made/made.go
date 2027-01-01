// Package made makes a year of disputes for the measuring programs. All of it is
// invented, and it's the same on every run. Each dispute goes through Decide, so
// no list has something in it that the rules forbid.
package made

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/money"
	"meridian/internal/pgtest"
	"meridian/internal/rulebook"
	"meridian/internal/sourced"
)

// D17 is the moment when dispute D-17 is opened. The disputes before and after it
// come at an even pace, and the last one of 100,000 is opened a year later.
var D17 = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

// Today is when the measuring programs ask their questions.
var Today = D17.AddDate(1, 0, 0)

const day = 24 * time.Hour

// A Moment is one event of a story, with its time and its cause.
type Moment struct {
	At    time.Time
	Who   string
	Event sourced.Event
}

// A story is a dispute that is being made up.
type story struct {
	now     time.Time
	dispute sourced.Dispute
	moments []Moment
}

// then lets time pass, and gives a command. After today, nothing happens any more.
func (s *story) then(wait time.Duration, who string, c sourced.Command) bool {
	s.now = s.now.Add(wait).Truncate(time.Second)
	if s.now.After(Today) {
		return false
	}
	events, err := sourced.Decide(s.dispute, c, s.now)
	if err != nil {
		panic(fmt.Sprintf("a story breaks a rule: %T: %v", c, err))
	}
	for _, e := range events {
		s.moments = append(s.moments, Moment{s.now, who, e})
	}
	s.dispute = sourced.Rebuild(s.dispute, events...)
	return true
}

func usd(cents int64) money.Money {
	m, err := money.New(cents, "USD")
	if err != nil {
		panic(err)
	}
	return m
}

// Story returns everything that happens to dispute number n.
func Story(n int) []Moment {
	if n == 17 {
		return acme()
	}
	r := rand.New(rand.NewPCG(uint64(n), 24))
	between := func(low, high time.Duration) time.Duration { return low + time.Duration(r.Float64()*float64(high-low)) }
	merchant := fmt.Sprintf("M-%d", 1+r.IntN(300))
	s := &story{now: D17.Add(time.Duration(n-17) * (365 * day / 100_000))}

	amount := 500 + r.Int64N(50_000)
	reason := []string{"goods_not_received", "goods_not_received", "not_as_described", "not_authorised", "charged_twice"}[r.IntN(5)]
	s.then(0, "network", sourced.OpenDispute{Merchant: disputes.MerchantID(merchant), Payment: disputes.PaymentID(fmt.Sprintf("P-%d", n)), Amount: usd(amount), Reason: reason})
	if r.Float64() < 0.1 && !s.then(between(0, 6*time.Hour), "farah", sourced.GiveEarlyCredit{Amount: usd(amount / 2)}) {
		return s.moments
	}
	for round := 1; ; round++ {
		due := s.dispute.EvidenceDueAt
		left := due.Sub(s.now)
		switch p := r.Float64(); {
		case p < 0.15:
			s.then(between(0, left), merchant, sourced.AcceptDispute{})
			return s.moments
		case p < 0.30:
			s.then(left, "clock", sourced.ExpireDispute{})
			return s.moments
		}
		// Half of the merchants answer at any time, and half wait for the last day.
		wait := between(0, left)
		if r.IntN(2) == 0 {
			wait = between(left-day, left)
		}
		if !s.then(wait, merchant, sourced.SendEvidence{Text: fmt.Sprintf("courier record %d: delivered to the address on the order, with a name, a date and a signature", n)}) {
			return s.moments
		}
		// We made up that evidence from the last day loses more often. So a question
		// about it has an answer to find.
		won := r.Float64() < 0.5
		if due.Sub(s.now) < day {
			won = r.Float64() < 0.35
		}
		if !s.then(between(14*day, 40*day), "network", sourced.RecordOutcome{Won: won}) || !won || round == 2 || r.Float64() > 0.12 {
			return s.moments
		}
		wait = between(day, 14*day)
		if !s.then(wait, "network", sourced.OpenSecondRound{EvidenceDueAt: s.now.Add(wait + 7*day).Truncate(time.Second)}) {
			return s.moments
		}
	}
}

// acme is the story that the chapter tells.
func acme() []Moment {
	s := &story{now: D17}
	at := func(month time.Month, day, hour int, who string, c sourced.Command) {
		s.then(time.Date(2027, month, day, hour, 0, 0, 0, time.UTC).Sub(s.now), who, c)
	}
	s.then(0, "network", sourced.OpenDispute{Merchant: "M-4", Payment: "P-88", Amount: usd(4250), Reason: "goods_not_received"})
	at(time.March, 2, 11, "farah", sourced.GiveEarlyCredit{Amount: usd(2000)})
	at(time.March, 5, 14, "M-4", sourced.SendEvidence{Text: "courier record: delivered 20 February, signed for"})
	at(time.March, 24, 10, "network", sourced.RecordOutcome{Won: true})
	at(time.April, 2, 9, "network", sourced.OpenSecondRound{EvidenceDueAt: time.Date(2027, time.April, 9, 9, 0, 0, 0, time.UTC)})
	at(time.April, 6, 16, "M-4", sourced.SendEvidence{Text: "a letter from the courier, with the driver's name"})
	at(time.April, 28, 10, "network", sourced.RecordOutcome{Won: false})
	return s.moments
}

// Database starts a private PostgreSQL with the real disputes tables and the
// event-sourced tables side by side.
func Database(ctx context.Context) (pool *pgxpool.Pool, remove func(), err error) {
	address, drop, err := pgtest.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	if pool, err = pgxpool.New(ctx, address); err != nil {
		return nil, nil, errors.Join(err, drop())
	}
	remove = func() { pool.Close(); _ = drop() }
	if err := errors.Join(sourced.Create(ctx, pool), pgstore.Migrate(ctx, pool)); err != nil {
		remove()
		return nil, nil, err
	}
	return pool, remove, nil
}

// DisputeColumns are the columns of the real disputes table from internal/disputes/pgstore.
var DisputeColumns = []string{
	"id", "merchant_id", "payment_id", "amount_cents", "currency", "reason", "status",
	"opened_at", "evidence_due_at", "evidence", "version", "closed_at",
	"case_opened_at", "rules_from", "answer_by",
	"second_opened_at", "first_due_at", "first_evidence", "first_closed_at", "case_ref",
}

// CreditColumns are the columns of the real early_credits table.
var CreditColumns = []string{"dispute_id", "id", "amount_cents", "currency", "given_at"}

// Fill puts disputes 1 to n into both designs, and returns the number of events.
// The events go through Append one by one, the way they'd come in real life.
func Fill(ctx context.Context, pool *pgxpool.Pool, n int) (events int, err error) {
	var wg sync.WaitGroup
	const workers = 8
	counts, errs := make([]int, workers), make([]error, workers)
	rows := make([][][]any, workers)
	credits := make([][][]any, workers)
	for w := range workers {
		wg.Go(func() {
			var now time.Time
			store := sourced.New(pool, func() time.Time { return now })
			for i := w + 1; i <= n && errs[w] == nil; i += workers {
				id := disputes.ID(fmt.Sprintf("D-%d", i))
				story := Story(i)
				var d sourced.Dispute
				for _, m := range story {
					now = m.At
					if errs[w] = store.Append(ctx, id, d.Version, m.Who, m.Event); errs[w] != nil {
						return
					}
					d = sourced.Apply(d, m.Event)
				}
				counts[w] += len(story)
				row, cs := RowsFor(id, story, d)
				rows[w] = append(rows[w], row)
				credits[w] = append(credits[w], cs...)
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return 0, err
	}
	for _, c := range counts {
		events += c
	}
	if _, err = pool.CopyFrom(ctx, pgx.Identifier{"disputes"}, DisputeColumns, pgx.CopyFromRows(slices.Concat(rows...))); err != nil {
		return 0, err
	}
	if allCredits := slices.Concat(credits...); len(allCredits) > 0 {
		if _, err = pool.CopyFrom(ctx, pgx.Identifier{"early_credits"}, CreditColumns, pgx.CopyFromRows(allCredits)); err != nil {
			return 0, err
		}
	}
	_, err = pool.Exec(ctx, "VACUUM ANALYZE")
	return events, err
}

// RowsFor builds one real disputes row and its early_credits rows from a story.
func RowsFor(id disputes.ID, story []Moment, d sourced.Dispute) ([]any, [][]any) {
	openedAt := story[0].At
	edition, ok := rulebook.Network.On(openedAt)
	rulesDay := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if ok {
		if parsed, err := time.Parse(time.DateOnly, edition.Name()); err == nil {
			rulesDay = parsed
		}
	}
	answerBy := d.EvidenceDueAt.Add(3 * day)

	var evidence any
	if d.Evidence != "" {
		evidence = d.Evidence
	}
	var closedAt any
	switch d.Status {
	case sourced.StatusAccepted, sourced.StatusExpired, sourced.StatusWon, sourced.StatusLost:
		closedAt = story[len(story)-1].At
	}

	var (
		secondOpenedAt any
		firstDueAt     any
		firstEvidence  any
		firstClosedAt  any
		creditRows     [][]any
		creditNum      int
	)
	for _, m := range story {
		switch e := m.Event.(type) {
		case sourced.EarlyCreditGiven:
			creditNum++
			creditRows = append(creditRows, []any{
				string(id), fmt.Sprintf("F-%s-%d", id, creditNum), e.Amount.Minor(), e.Amount.Currency(), m.At,
			})
		case sourced.DisputeOpened:
			if d.Round == 2 {
				firstDueAt = e.EvidenceDueAt
			}
		case sourced.EvidenceSent:
			if d.Round == 2 && firstEvidence == nil {
				firstEvidence = e.Text
			}
		case sourced.DisputeWon:
			if d.Round == 2 && firstClosedAt == nil {
				firstClosedAt = m.At
			}
		case sourced.SecondRoundOpened:
			secondOpenedAt = m.At
		}
	}

	row := []any{
		string(id), string(d.Merchant), string(d.Payment), d.Amount.Minor(), d.Amount.Currency(), d.Reason, string(d.Status),
		openedAt, d.EvidenceDueAt, evidence, int64(d.Version), closedAt,
		openedAt, rulesDay, answerBy,
		secondOpenedAt, firstDueAt, firstEvidence, firstClosedAt, fmt.Sprintf("NET-%s", id),
	}
	return row, creditRows
}

// Times are how long several runs of one thing took.
type Times []time.Duration

// Take runs f that often, and once more before that to warm up.
func Take(runs int, f func() error) (Times, error) {
	var all Times
	for i := range runs + 1 {
		start := time.Now()
		if err := f(); err != nil {
			return nil, err
		}
		if i > 0 {
			all = append(all, time.Since(start))
		}
	}
	slices.Sort(all)
	return all, nil
}

// Median is the time in the middle.
func (t Times) Median() time.Duration { return t[len(t)/2] }

// String is the median, and then the fastest and the slowest run.
func (t Times) String() string {
	return fmt.Sprintf("%10s   %10s to %s", Short(t.Median()), Short(t[0]), Short(t[len(t)-1]))
}

// Short prints a time with three digits that matter.
func Short(d time.Duration) string {
	switch {
	case d < 10*time.Microsecond:
		return fmt.Sprintf("%.1f µs", float64(d)/1e3)
	case d < time.Millisecond:
		return fmt.Sprintf("%.0f µs", float64(d)/1e3)
	case d < time.Second:
		return fmt.Sprintf("%.2f ms", float64(d)/1e6)
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}
