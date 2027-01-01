package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"meridian/api"
	"meridian/internal/archive"
	"meridian/internal/archive/questions"
	"meridian/internal/board"
	"meridian/internal/messaging/natstest"
	"meridian/internal/network/fakenet"
)

var tellStory = flag.Bool("story", false, "play the spring of chapter 21")

// TestTheStory plays a spring at Meridian through the finished program, with a clock that
// we set. Then it asks the archive that the program has made.
func TestTheStory(t *testing.T) {
	if !*tellStory {
		t.Skip("only for the measurements")
	}
	place := t.TempDir()
	day := func(month time.Month, d, hour int) time.Time {
		return time.Date(2027, month, d, hour, 0, 0, 0, time.UTC)
	}
	var s *service
	fake := fakenet.New(func() time.Time { return s.clock.now() })
	netSrv := httptest.NewServer(fake)
	t.Cleanup(netSrv.Close)
	s = startService(t, quickly, func(with *setup) {
		with.natsURL = natstest.Start(t).URL
		with.networkURL, with.networkKey, with.networkHTTP = netSrv.URL, "test-key", netSrv.Client()
		with.networkEvery, with.boardEvery = 50*time.Millisecond, 20*time.Millisecond
		with.archiveDir, with.archivePause, with.archiveEvery = place, 5*time.Millisecond, 100*time.Millisecond
	})
	disk, err := archive.OpenFolder(place)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	a := archive.New(disk.Files(), 4)
	// has waits until the archive has the n-th event of this kind about a dispute, so that
	// the clock isn't set forward while something is still on its way.
	has := func(id, subject string, n int) {
		t.Helper()
		soon(t, func() error {
			got := 0
			for r, err := range a.Read(t.Context(), time.Time{}, day(12, 1, 0), "event."+subject) {
				if err != nil {
					return err
				}
				if r.About == id {
					got++
				}
			}
			if got < n {
				return fmt.Errorf("the archive has %d of %s about %s; want %d", got, subject, id, n)
			}
			return nil
		})
	}
	open := func(reason string) string {
		got, err := s.staff.OpenDisputeWithResponse(t.Context(), api.NewDispute{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: reason})
		if err != nil || got.JSON201 == nil {
			t.Fatalf("opening a dispute: %v, %s", err, said(got))
		}
		has(got.JSON201.ID, "ledger.money_moved", 1)
		return got.JSON201.ID
	}

	// D-1 to D-16 are Ana's, entered by hand. D-1 to D-12 are answered after two days, the
	// others on the last one.
	reasons := []string{"goods_not_received", "not_as_described", "duplicate"}
	s.clock.set(day(time.February, 15, 9))
	var first []string
	for i := range 16 {
		first = append(first, open(reasons[i%3]))
	}
	due := s.read(t, "D-1").EvidenceDueAt
	s.clock.set(day(time.February, 17, 10))
	for _, id := range first[:12] {
		s.answer(t, id)
		has(id, "disputes.evidence_sent", 1)
	}
	s.clock.set(due.Add(-time.Hour))
	for _, id := range first[12:15] {
		s.answer(t, id)
		has(id, "disputes.evidence_sent", 1)
	}
	if got, err := s.acme.AcceptDisputeWithResponse(t.Context(), "D-16"); err != nil || got.JSON200 == nil {
		t.Fatalf("giving up D-16: %v, %s", err, said(got))
	}
	has("D-16", "disputes.dispute_accepted", 1)

	// D-17 comes from the card network.
	s.clock.set(day(time.March, 1, 9))
	fake.Chargeback(fakenet.Example)
	has("D-17", "ledger.money_moved", 1)
	s.clock.set(day(time.March, 5, 14))
	s.answer(t, "D-17")
	has("D-17", "network.evidence_passed_on", 1)

	s.clock.set(day(time.March, 12, 11))
	for i, id := range first[:15] {
		outcome := "won"
		if i%2 == 1 || i == 14 {
			outcome = "lost"
		}
		s.outcome(t, id, outcome)
		has(id, "ledger.money_moved", 2)
	}
	s.clock.set(day(time.March, 24, 10))
	fake.Close("88-1042", "1", "ACQ")
	has("D-17", "ledger.money_moved", 2)
	s.clock.set(day(time.April, 2, 9))
	second := fakenet.Example
	second.Stage, second.RspBy = "2", "270412"
	fake.Chargeback(second)
	has("D-17", "ledger.money_moved", 3)
	s.clock.set(day(time.April, 6, 16))
	s.answer(t, "D-17")
	has("D-17", "network.evidence_passed_on", 2)
	s.clock.set(day(time.April, 28, 10))
	fake.Close("88-1042", "2", "ISS")
	has("D-17", "ledger.money_moved", 4)

	out := os.Stdout
	fmt.Fprintln(out, "how D-17 went")
	history, err := questions.History(t.Context(), a, "D-17", day(1, 1, 0), day(12, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range history {
		var more struct {
			Won  *bool
			Held *int64 `json:"held_cents"`
		}
		_ = json.Unmarshal(r.Data, &more)
		note := ""
		if more.Won != nil {
			note = fmt.Sprintf("won: %t", *more.Won)
		}
		if more.Held != nil {
			note = fmt.Sprintf("held: %d", *more.Held)
		}
		fmt.Fprintln(out, strings.TrimRight(fmt.Sprintf("  %-12s %-32s %s", r.Time.Format("2 Jan 15:04"), strings.TrimPrefix(r.Subject, "event."), note), " "))
	}
	fmt.Fprintln(out, "\nwaiting for their merchant")
	for _, at := range []time.Time{day(2, 16, 0), day(3, 2, 0), day(3, 20, 0), day(4, 3, 0)} {
		n, err := questions.WaitingAt(t.Context(), a, at)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(out, "  %-12s %d\n", at.Format("2 Jan 15:04"), n)
	}
	earlier, last, err := questions.LastDay(t.Context(), a, day(2, 1, 0), day(4, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(out, "\nfirst rounds, answered earlier: %d won, %d lost; on the last day: %d won, %d lost\n", earlier.Won, earlier.Lost, last.Won, last.Lost)
	won, err := questions.WonByReason(t.Context(), a, day(3, 1, 0), day(6, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(out, "won from March to May, by reason:", won)

	// The board again, this time only from the files.
	pool := s.books(t).pool
	overview := board.New(pool)
	rows := func(edition int) string {
		var all string
		err := pool.QueryRow(context.Background(), `SELECT string_agg((to_jsonb(b) - 'edition')::text, E'\n' ORDER BY dispute) FROM board b WHERE edition = $1`, edition).Scan(&all)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	keeps := &archivist{disk: disk, now: func() time.Time { return day(12, 1, 0) }, log: slog.New(slog.DiscardHandler)}
	begin := time.Now()
	if err := keeps.fill(t.Context(), overview, 9); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(out, "\nthe board from the files alone took %d ms, and has the same %d rows: %t\n", time.Since(begin).Milliseconds(), strings.Count(rows(9), "\n")+1, rows(9) == rows(1))
}
