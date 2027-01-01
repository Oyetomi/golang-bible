package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/archive"
	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

func TestMissing(t *testing.T) {
	t.Parallel()
	pool := pgtest.Pool(t)
	if err := outbox.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	disk, err := archive.OpenFolder(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { disk.Close() })
	day := func(d, hour int) time.Time { return time.Date(2027, time.March, d, hour, 0, 0, 0, time.UTC) }
	keeps := &archivist{disk: disk, pool: pool, now: func() time.Time { return day(10, 1) }, log: slog.New(slog.DiscardHandler)}
	writer := archive.NewWriter(disk, 1, time.Millisecond, keeps.now)

	const sent, kept = 1, 2
	number := 0
	happened := func(at time.Time, subject string, where int) {
		t.Helper()
		number++
		m := messaging.Message{ID: fmt.Sprint("m-", number), Subject: subject, About: "D-17", Time: at, CorrelationID: "c", Data: json.RawMessage(`{"dispute_id":"D-17"}`)}
		if where&kept != 0 {
			if err := writer.Keep(t.Context(), m); err != nil {
				t.Fatal(err)
			}
		}
		err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			if where&sent == 0 {
				return nil
			}
			if err := outbox.Write(t.Context(), tx, m.About, m); err != nil {
				return err
			}
			_, err := tx.Exec(t.Context(), `UPDATE outbox SET sent_at = now() WHERE id = $1`, m.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	missing := func() []string {
		t.Helper()
		lines, err := keeps.missing(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return lines
	}

	for d := 4; d <= 9; d++ {
		happened(day(d, 9), "event.disputes.dispute_opened", sent|kept)
		happened(day(d, 23), "event.ledger.money_moved", sent|kept)
	}
	if got := missing(); len(got) != 0 {
		t.Fatalf("everything was kept, and missing returned %q; want nothing", got)
	}
	happened(day(10, 0), "event.disputes.evidence_sent", sent)
	if got := missing(); len(got) != 0 {
		t.Fatalf("an event of today is still on its way, and missing returned %q; want nothing before the day is over", got)
	}
	happened(day(2, 9), "event.disputes.dispute_opened", kept)
	if got := missing(); len(got) != 0 {
		t.Fatalf("the outbox has forgotten an event that's eight days old, and missing returned %q; want nothing about days that it doesn't remember", got)
	}
	happened(day(8, 9), "event.public.dispute_opened_v1", kept)
	if got := missing(); len(got) != 0 {
		t.Fatalf("a public event never goes through the outbox, and missing returned %q; want nothing", got)
	}
	happened(day(9, 11), "event.disputes.evidence_sent", sent|kept)
	happened(day(9, 12), "event.disputes.evidence_sent", sent)
	want := "2027-03-09 event.disputes.evidence_sent: 2 published, 1 kept"
	if got := missing(); len(got) != 1 || got[0] != want {
		t.Fatalf("one event of yesterday was lost, and missing returned %q; want %q", got, want)
	}
	pool.Close()
	if lines, err := keeps.missing(context.Background()); err == nil {
		t.Errorf("the database is gone, and missing returned %q and no error", lines)
	}
}

// The whole way: a merchant answers, and the events are in files. Then a file is lost, and
// the next night somebody hears of it.
func TestTheArchiveInTheProgram(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	s := startService(t, quickly, func(with *setup) {
		with.natsURL = natstest.Start(t).URL
		with.archiveDir, with.archivePause, with.archiveEvery = place, 5*time.Millisecond, 20*time.Millisecond
	})
	files := os.DirFS(place)
	names := func() (all []string) {
		_ = fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(name, ".jsonl.gz") {
				all = append(all, name)
			}
			return nil
		})
		return all
	}
	story := func() (got []string, err error) {
		for r, err := range archive.New(files, 1).Read(t.Context(), time.Time{}, s.clock.now().AddDate(1, 0, 0)) {
			if err != nil {
				return nil, err
			}
			if !strings.HasPrefix(r.Subject, "event.public.") {
				got = append(got, r.About+" "+strings.TrimPrefix(r.Subject, "event."))
			}
		}
		return got, nil
	}

	id := s.open(t).ID
	soon(t, func() error {
		got, err := story()
		if err != nil || len(got) != 2 {
			return fmt.Errorf("%s was opened, and the archive has %q (error %v); want two events, that it was opened and that money was held", id, got, err)
		}
		return nil
	})
	before := names()
	s.clock.set(s.clock.now().Add(time.Minute))
	s.answer(t, id)
	soon(t, func() error {
		got, err := story()
		if err != nil || len(got) != 3 || got[2] != id+" disputes.evidence_sent" {
			return fmt.Errorf("Acme has answered, and the archive has %q (error %v); want a third event, that evidence was sent", got, err)
		}
		return nil
	})
	if log := s.log.String(); strings.Contains(log, "don't agree") {
		t.Errorf("the day isn't over, and the program says that something is missing:\n%s", log)
	}

	lost := errors.New("the evidence isn't in a file of its own")
	for _, name := range names() {
		if len(before) > 0 && name > before[len(before)-1] {
			lost = os.Remove(filepath.Join(place, name))
		}
	}
	if lost != nil {
		t.Fatal(lost)
	}
	s.clock.set(s.clock.now().AddDate(0, 0, 1))
	soon(t, func() error {
		if log := s.log.String(); !strings.Contains(log, "2027-03-01 event.disputes.evidence_sent: 1 published, 0 kept") {
			return errors.New("a file was lost, the night came, and nobody was told that the evidence of 1 March is missing")
		}
		return nil
	})
	soon(t, func() error {
		if got := names(); len(got) != 1 {
			return fmt.Errorf("the night is over, and 1 March has the files %q; want one", got)
		}
		return nil
	})
}

// D-1 is older than anything that the broker still has. It's in the archive, so a new
// edition of the board has it, too.
func TestOldEventsForANewBoard(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	disk, err := archive.OpenFolder(place)
	if err != nil {
		t.Fatal(err)
	}
	autumn := time.Date(2026, time.November, 2, 9, 0, 0, 0, time.UTC)
	records := []archive.Record{
		{ID: "m-1", Subject: "event.disputes.dispute_opened", About: "D-1", Time: autumn, Data: json.RawMessage(`{"dispute_id":"D-1","merchant_id":"M-4","amount_cents":4250,"currency":"USD","evidence_due_at":"2026-11-09T09:00:00Z","dispute_version":1}`)},
		{ID: "m-2", Subject: "event.disputes.something_else", About: "D-1", Time: autumn.Add(time.Hour), Data: json.RawMessage(`{}`)},
		{ID: "m-3", Subject: "event.disputes.evidence_sent", About: "D-1", Time: autumn.Add(2 * time.Hour), Data: json.RawMessage(`{"dispute_id":"D-1","dispute_version":2}`)},
	}
	if err := errors.Join(archive.Import(disk, "", autumn, records), disk.Close()); err != nil {
		t.Fatal(err)
	}
	s := startService(t, quickly, func(with *setup) {
		with.natsURL = natstest.Start(t).URL
		with.archiveDir, with.archivePause, with.boardEvery = place, 5*time.Millisecond, 20*time.Millisecond
	})
	soon(t, func() error {
		r, ok := s.board(t)["D-1"]
		if !ok || r.Status != "evidence_sent" || r.AmountCents != 4250 {
			return fmt.Errorf("the board has %+v for D-1, whose events are only in the archive; want its amount, and evidence_sent", r)
		}
		return nil
	})
}
