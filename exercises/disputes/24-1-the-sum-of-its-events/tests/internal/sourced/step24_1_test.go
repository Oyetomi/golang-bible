package sourced

import (
	"testing"
	"time"

	"meridian/internal/money"
)

// D-17, as it happened. Every step of this chapter uses it.
var (
	opened    = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	due       = opened.AddDate(0, 0, 7)
	secondDue = time.Date(2027, time.April, 9, 9, 0, 0, 0, time.UTC)

	d17 = []Event{
		DisputeOpened{Merchant: "M-4", Payment: "P-88", Amount: usd(4250), Reason: "goods_not_received", EvidenceDueAt: due},
		EarlyCreditGiven{usd(2000)},
		EvidenceSent{"courier record"},
		DisputeWon{},
		SecondRoundOpened{secondDue},
		EvidenceSent{"a letter from the courier"},
		DisputeLost{},
	}
)

func usd(cents int64) money.Money {
	m, err := money.New(cents, "USD")
	if err != nil {
		panic(err)
	}
	return m
}

func TestApply(t *testing.T) {
	afterOpening := Dispute{
		Version: 1, Merchant: "M-4", Payment: "P-88", Amount: usd(4250), Reason: "goods_not_received",
		Status: StatusNeedsEvidence, Round: 1, EvidenceDueAt: due,
	}
	want := func(t *testing.T, story string, got, want Dispute) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n got %+v\nwant %+v", story, got, want)
		}
	}

	t.Run("a dispute that was only opened needs evidence", func(t *testing.T) {
		want(t, "after dispute opened", Rebuild(Dispute{}, d17[:1]...), afterOpening)
	})
	t.Run("evidence that was sent is kept", func(t *testing.T) {
		d := afterOpening
		d.Version, d.Status, d.Evidence = 2, StatusEvidenceSent, "courier record"
		want(t, "after opened, evidence sent", Rebuild(Dispute{}, d17[0], d17[2]), d)
	})
	t.Run("each ending has a status of its own", func(t *testing.T) {
		for _, tc := range []struct {
			end  Event
			want Status
		}{
			{DisputeAccepted{}, StatusAccepted},
			{DisputeExpired{}, StatusExpired},
			{DisputeWon{}, StatusWon},
			{DisputeLost{}, StatusLost},
		} {
			if got := Apply(afterOpening, tc.end).Status; got != tc.want {
				t.Errorf("Apply with %T gives the status %q; want %q", tc.end, got, tc.want)
			}
		}
	})
	t.Run("early credits add up", func(t *testing.T) {
		d := Rebuild(afterOpening, EarlyCreditGiven{usd(2000)}, EarlyCreditGiven{usd(500)})
		if d.Credited != 2500 {
			t.Errorf("after credits of 2000 and 500 cents, Credited is %d; want 2500", d.Credited)
		}
	})
	t.Run("a second round waits for new evidence, until its own due moment", func(t *testing.T) {
		d := afterOpening
		d.Version, d.Credited, d.Round, d.EvidenceDueAt = 5, 2000, 2, secondDue
		want(t, "after second round opened", Rebuild(Dispute{}, d17[:5]...), d)
	})
	t.Run("the whole list of D-17 adds up to a lost dispute", func(t *testing.T) {
		d := afterOpening
		d.Version, d.Credited, d.Round, d.EvidenceDueAt = 7, 2000, 2, secondDue
		d.Status, d.Evidence = StatusLost, "a letter from the courier"
		want(t, "after all seven events", Rebuild(Dispute{}, d17...), d)
	})
	t.Run("an event counts, even when today's rules would refuse it", func(t *testing.T) {
		d := Rebuild(Dispute{}, d17[0], DisputeLost{}, EvidenceSent{"too late, by today's rules"})
		if d.Status != StatusEvidenceSent || d.Evidence == "" {
			t.Errorf("after lost and then evidence sent, the status is %q and the evidence %q; want evidence_sent, with its text", d.Status, d.Evidence)
		}
	})
	t.Run("the version is the number of events", func(t *testing.T) {
		for n := range len(d17) + 1 {
			if got := Rebuild(Dispute{}, d17[:n]...).Version; got != n {
				t.Errorf("after %d events the version is %d", n, got)
			}
		}
	})
}
