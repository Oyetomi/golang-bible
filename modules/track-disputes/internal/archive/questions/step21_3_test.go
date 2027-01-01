package questions

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"meridian/internal/archive"
)

func on(month time.Month, day, hour int) time.Time {
	return time.Date(2027, month, day, hour, 0, 0, 0, time.UTC)
}

// library is an archive with six disputes. D-17 was won in March and lost in April.
func library(t *testing.T) *archive.Archive {
	t.Helper()
	disk, err := archive.OpenFolder(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { disk.Close() })
	var records []archive.Record
	add := func(at time.Time, id, subject, more string) {
		records = append(records, archive.Record{
			ID: fmt.Sprintf("m%d", len(records)), Subject: subject, Time: at,
			Data: []byte(fmt.Sprintf(`{"dispute_id":%q%s}`, id, more)),
		})
	}
	open := func(at time.Time, id, reason string) {
		add(at, id, opened, fmt.Sprintf(`,"reason":%q,"evidence_due_at":%q`, reason, at.AddDate(0, 0, 7).Format(time.RFC3339)))
	}
	open(on(time.February, 20, 9), "D-3", "duplicate") // before spring
	add(on(time.February, 22, 9), "D-3", evidence, "")
	open(on(time.March, 1, 9), "D-17", "goods_not_received")
	add(on(time.March, 5, 14), "D-17", evidence, "")
	open(on(time.March, 10, 9), "D-22", "goods_not_received")
	add(on(time.March, 12, 9), "D-3", decided, `,"won":true`)
	add(on(time.March, 17, 8), "D-22", evidence, "") // an hour before the end
	add(on(time.March, 24, 10), "D-17", decided, `,"won":true`)
	add(on(time.April, 2, 9), "D-17", secondRound, `,"evidence_due_at":"2027-04-09T09:00:00Z"`)
	add(on(time.April, 3, 9), "D-22", decided, `,"won":false`)
	add(on(time.April, 6, 16), "D-17", evidence, "")
	open(on(time.April, 20, 9), "D-31", "duplicate")
	// D-1 and D-2 are older than the archive.
	add(on(time.April, 25, 9), "D-1", imported, `,"reason":"processing_error","status":"evidence_sent"`)
	add(on(time.April, 25, 9), "D-2", imported, `,"reason":"processing_error","status":"needs_evidence"`)
	add(on(time.May, 20, 9), "D-1", decided, `,"won":true`)
	add(on(time.April, 28, 10), "D-17", decided, `,"won":false`)
	if err := archive.Import(disk, "a test", on(time.May, 1, 9), records); err != nil {
		t.Fatal(err)
	}
	return archive.New(disk.Files(), 3)
}

func TestQuestions(t *testing.T) {
	a := library(t)
	t.Run("a win counts when the dispute is still won at the end", func(t *testing.T) {
		for _, tc := range []struct {
			to   time.Time
			want map[string]int
		}{
			{on(time.April, 1, 0), map[string]int{"duplicate": 1, "goods_not_received": 1}},
			{on(time.June, 1, 0), map[string]int{"duplicate": 1, "processing_error": 1}}, // D-17 was opened again
		} {
			got, err := WonByReason(t.Context(), a, on(time.March, 1, 0), tc.to)
			if err != nil || !maps.Equal(got, tc.want) {
				t.Errorf("from 1 March to %s, won by reason: %v (error %v); want %v", tc.to.Format("2 January"), got, err, tc.want)
			}
		}
	})
	t.Run("the story of D-17", func(t *testing.T) {
		history, err := History(t.Context(), a, "D-17", on(time.January, 1, 0), on(time.June, 1, 0))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range history {
			got = append(got, r.Time.Format("2 Jan ")+strings.TrimPrefix(r.Subject, "event.disputes."))
		}
		want := "1 Mar dispute_opened, 5 Mar evidence_sent, 24 Mar dispute_decided, 2 Apr second_round_opened, 6 Apr evidence_sent, 28 Apr dispute_decided"
		if story := strings.Join(got, ", "); story != want {
			t.Errorf("the story is\n%s\nwant\n%s", story, want)
		}
	})
	t.Run("who was waiting for a merchant", func(t *testing.T) {
		for _, tc := range []struct {
			at   time.Time
			want int
		}{{on(time.March, 11, 0), 1}, {on(time.March, 20, 0), 0}, {on(time.April, 3, 0), 1}, {on(time.May, 1, 0), 2}} {
			if got, err := WaitingAt(t.Context(), a, tc.at); err != nil || got != tc.want {
				t.Errorf("on %s, %d disputes waited (error %v); want %d", tc.at.Format("2 January"), got, err, tc.want)
			}
		}
	})
	t.Run("answers on the last day", func(t *testing.T) {
		earlier, lastDay, err := LastDay(t.Context(), a, on(time.January, 1, 0), on(time.May, 1, 0))
		if want := (Outcomes{Won: 2}); err != nil || earlier != want {
			t.Errorf("answered earlier: %+v (error %v); want %+v, which are D-3 and the first round of D-17", earlier, err, want)
		}
		if want := (Outcomes{Lost: 1}); lastDay != want {
			t.Errorf("answered on the last day: %+v; want %+v, which is D-22", lastDay, want)
		}
	})
}
