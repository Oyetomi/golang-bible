package main

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/archive"
	"meridian/internal/exam"
	"meridian/internal/messaging"
)

// watch looks at the disputes again and again, so that everybody in the exam knows how
// theirs is doing. While the database is away, they know what they knew before.
func (x *examination) watch() {
	for x.ctx.Err() == nil {
		if all, err := x.disputes(x.ctx); err == nil {
			x.mu.Lock()
			for _, d := range all {
				x.seen[d.Payment] = d
			}
			x.mu.Unlock()
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (x *examination) dispute(payment string) (exam.Dispute, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	d, ok := x.seen[payment]
	return d, ok
}

func (x *examination) disputes(ctx context.Context) ([]exam.Dispute, error) {
	return rows(ctx, x, `
		SELECT id, merchant_id, payment_id, coalesce(case_ref, ''), amount_cents, status,
		       CASE WHEN second_opened_at IS NULL THEN 1 ELSE 2 END,
		       coalesce(evidence, ''), coalesce(first_evidence, ''), version, evidence_due_at, coalesce(closed_at, '0001-01-01Z')
		FROM disputes ORDER BY opened_at, id`,
		func(row pgx.CollectableRow) (d exam.Dispute, err error) {
			err = row.Scan(&d.ID, &d.Merchant, &d.Payment, &d.Case, &d.Cents, &d.Status, &d.Round,
				&d.Evidence, &d.FirstEvidence, &d.Version, &d.DueAt, &d.ClosedAt)
			d.ClosedAt = d.ClosedAt.UTC()
			return d, err
		})
}

func rows[T any](ctx context.Context, x *examination, sql string, scan pgx.RowToFunc[T]) ([]T, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	got, err := x.pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(got, scan)
}

// look sees what is still moving. The two numbers that only grow come last.
func (x *examination) look(ctx context.Context, js jetstream.JetStream, broker *messaging.Broker) (l exam.Look, err error) {
	lines, err := broker.Lag(ctx, time.Now())
	if err != nil {
		return l, err
	}
	for _, line := range lines {
		l.InHand += int(line.Pending) + line.AckPending
	}
	l.Notices = len(x.net.Waiting())
	if err := x.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM outbox WHERE sent_at IS NULL),
		       (SELECT count(*) FROM chases WHERE wake_at IS NOT NULL)`).Scan(&l.Waiting, &l.Following); err != nil {
		return l, err
	}
	if err := x.pool.QueryRow(ctx, `SELECT coalesce(max(position), 0) FROM outbox`).Scan(&l.Written); err != nil {
		return l, err
	}
	for _, name := range []string{"EVENTS", "COMMANDS", "DEAD"} {
		s, err := js.Stream(ctx, name)
		if err != nil {
			return l, err
		}
		l.Stored += s.CachedInfo().State.LastSeq
	}
	return l, nil
}

// rest waits until nothing moves any more, and then writes down all that is there.
func (x *examination) rest(t *testing.T) exam.End {
	t.Helper()
	ctx := x.ctx
	nc, err := nats.Connect(x.victims[2].paper.Broker)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	broker, err := messaging.Connect(ctx, x.victims[2].paper.Broker, messaging.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	var before exam.Look
	patience := x.paper.real(30 * time.Second)
	limit := time.Now().Add(patience)
	for {
		now, err := x.look(ctx, js, broker)
		if err == nil && exam.Quiet(before, now) {
			break
		}
		if time.Now().After(limit) {
			t.Errorf("%v after the last request, the system hasn't come to rest: %+v, %v", patience.Round(time.Second), now, err)
			break
		}
		before = now
		time.Sleep(50 * time.Millisecond)
	}

	end := exam.End{
		At: x.paper.now(), Notes: x.diary.Notes(), Archive: map[string]bool{}, Board: map[string]exam.BoardRow{},
		AtNetwork: map[string][]string{}, Notices: len(x.net.Waiting()),
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal("reading the end: ", err)
		}
	}
	end.Disputes, err = x.disputes(ctx)
	must(err)
	for _, d := range end.Disputes {
		if d.Case != "" {
			end.AtNetwork[d.Case] = x.net.Evidence(d.Case)
		}
	}
	end.Entries, err = rows(ctx, x, `
		SELECT dispute, round, reason, (SELECT json_object_agg(account, minor) FROM ledger_lines WHERE entry = e.id)
		FROM ledger_entries AS e`,
		func(row pgx.CollectableRow) (e exam.Entry, err error) {
			return e, row.Scan(&e.Dispute, &e.Round, &e.Reason, &e.Lines)
		})
	must(err)
	end.Messages, err = rows(ctx, x, `SELECT id, subject, about, sent_at IS NOT NULL FROM outbox ORDER BY position`, pgx.RowToStructByPos[exam.Message])
	must(err)
	type shown struct {
		dispute string
		row     exam.BoardRow
	}
	board, err := rows(ctx, x, `SELECT dispute, status, held_cents FROM board JOIN board_shown USING (edition)`,
		func(row pgx.CollectableRow) (s shown, err error) {
			return s, row.Scan(&s.dispute, &s.row.Status, &s.row.Held)
		})
	must(err)
	for _, s := range board {
		end.Board[s.dispute] = s.row
	}
	must(x.pool.QueryRow(ctx, `SELECT count(*) FROM chases WHERE state <> 'done'`).Scan(&end.Following))
	for l, err := range broker.Letters(ctx) {
		must(err)
		end.Dead = append(end.Dead, exam.Letter{About: l.About, Why: l.Reason})
	}
	disk, err := archive.OpenFolder(x.victims[2].paper.Archive)
	must(err)
	defer disk.Close()
	for r, err := range archive.New(disk.Files(), 4).Read(ctx, firstDay.AddDate(0, 0, -1), end.At.AddDate(0, 0, 1)) {
		must(err)
		end.Archive[r.ID] = true
	}
	x.mail.mu.Lock()
	end.Mail = append(end.Mail, x.mail.letters...)
	x.mail.mu.Unlock()
	return end
}
