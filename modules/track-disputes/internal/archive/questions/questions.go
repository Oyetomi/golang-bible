// Package questions asks the archive about disputes.
package questions

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"meridian/internal/archive"
)

// The events of the disputes part, under the names that chapter 6 found.
const (
	opened      = "event.disputes.dispute_opened"
	evidence    = "event.disputes.evidence_sent"
	accepted    = "event.disputes.dispute_accepted"
	expired     = "event.disputes.dispute_expired"
	decided     = "event.disputes.dispute_decided" // won or lost, and it says which
	secondRound = "event.disputes.second_round_opened"

	// imported isn't news. It holds the row of a dispute that's older than the archive.
	imported = "event.disputes.dispute_imported"
)

// longest is more than any dispute has ever taken. A question about March has to read
// the openings of December.
const longest = 120 * 24 * time.Hour

// facts are the fields that the questions need. Whatever else is in an event doesn't
// bother them.
type facts struct {
	DisputeID     string    `json:"dispute_id"`
	Reason        string    `json:"reason"`
	Status        string    `json:"status"` // only when it was imported
	Won           bool      `json:"won"`    // only when it was decided
	EvidenceDueAt time.Time `json:"evidence_due_at"`
}

// each reads the events on these subjects and calls work with what's in them.
func each(ctx context.Context, a *archive.Archive, from, to time.Time, work func(archive.Record, facts), subjects ...string) error {
	for r, err := range a.Read(ctx, from, to, subjects...) {
		if err != nil {
			return err
		}
		var f facts
		if err := json.Unmarshal(r.Data, &f); err != nil {
			return fmt.Errorf("%s %s: %w", r.Subject, r.ID, err)
		}
		work(r, f)
	}
	return nil
}

// WonByReason says how many disputes were won in a span of time and hadn't been opened
// again by its end, by the reason they were opened for.
func WonByReason(ctx context.Context, a *archive.Archive, from, to time.Time) (map[string]int, error) {
	reasons := map[string]string{} // of every dispute that we've seen opened
	wins := map[string]bool{}      // the disputes that are won at the moment
	err := each(ctx, a, from.Add(-longest), to, func(r archive.Record, f facts) {
		switch r.Subject {
		case opened, imported:
			reasons[f.DisputeID] = f.Reason
		case decided:
			if f.Won && !r.Time.Before(from) {
				wins[f.DisputeID] = true
			}
		case secondRound:
			delete(wins, f.DisputeID)
		}
	}, opened, imported, decided, secondRound)
	if err != nil {
		return nil, err
	}
	byReason := map[string]int{}
	for id := range wins {
		reason, ok := reasons[id]
		if !ok {
			reason = "unknown" // better a line that looks strange than a sum that's too small
		}
		byReason[reason]++
	}
	return byReason, nil
}

// History returns everything that happened to one dispute, the oldest first.
func History(ctx context.Context, a *archive.Archive, disputeID string, from, to time.Time) ([]archive.Record, error) {
	var history []archive.Record
	err := each(ctx, a, from, to, func(r archive.Record, f facts) {
		if f.DisputeID == disputeID {
			history = append(history, r)
		}
	})
	return history, err
}

// WaitingAt says how many disputes were waiting for their merchant at a moment.
func WaitingAt(ctx context.Context, a *archive.Archive, at time.Time) (int, error) {
	waiting := map[string]bool{}
	err := each(ctx, a, at.Add(-longest), at, func(r archive.Record, f facts) {
		if r.Subject == opened || r.Subject == secondRound || f.Status == "needs_evidence" {
			waiting[f.DisputeID] = true
		} else {
			delete(waiting, f.DisputeID)
		}
	}, opened, imported, secondRound, evidence, accepted, expired, decided)
	return len(waiting), err
}

// Outcomes counts how disputes ended.
type Outcomes struct{ Won, Lost int }

// LastDay compares merchants who answered on the last day with those who answered
// earlier. It looks at the first round of disputes that were opened in a span of time.
func LastDay(ctx context.Context, a *archive.Archive, from, to time.Time) (earlier, lastDay Outcomes, err error) {
	due := map[string]time.Time{}
	last := map[string]bool{} // answered, and on the last day or not
	err = each(ctx, a, from, to.Add(longest), func(r archive.Record, f facts) {
		id := f.DisputeID
		switch r.Subject {
		case opened:
			if r.Time.Before(to) {
				due[id] = f.EvidenceDueAt
			}
		case evidence:
			if end, ok := due[id]; ok {
				last[id] = end.Sub(r.Time) <= 24*time.Hour
			}
		case decided:
			onLast, ok := last[id]
			if !ok {
				return // opened outside the span, or lost without an answer
			}
			count := &earlier
			if onLast {
				count = &lastDay
			}
			if f.Won {
				count.Won++
			} else {
				count.Lost++
			}
			delete(due, id) // a second round is another story
			delete(last, id)
		}
	}, opened, evidence, decided)
	return earlier, lastDay, err
}
