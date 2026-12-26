package disputes_test

import (
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/rulebook"
)

// utc returns a moment in 2027.
func utc(month time.Month, day, hour int) time.Time {
	return time.Date(2027, month, day, hour, 0, 0, 0, time.UTC)
}

// about returns details with a reason, and with the moment when the network opened the
// case.
func about(reason string, caseAt time.Time) disputes.Details {
	in := acme()
	in.Reason, in.CaseAt = reason, caseAt
	return in
}

// wantDates opens a dispute and checks what it knows about its dates.
func wantDates(t *testing.T, in disputes.Details, now time.Time, rules string, answerBy, due time.Time) {
	t.Helper()
	d, err := disputes.Open(in, now)
	if err != nil {
		t.Errorf("Open of a case from %v about %s returned the error %v; want none", in.CaseAt, in.Reason, err)
		return
	}
	if d.RulesFrom() != rules {
		t.Errorf("a case from %v about %s, opened here at %v, has the rules from %q; want those from %s", in.CaseAt, in.Reason, now, d.RulesFrom(), rules)
	}
	if !d.AnswerBy().Equal(answerBy) {
		t.Errorf("a case from %v about %s: the network waits until %v; want %v", in.CaseAt, in.Reason, d.AnswerBy(), answerBy)
	}
	if !d.EvidenceDueAt().Equal(due) {
		t.Errorf("a case from %v about %s: evidence is due at %v; want %v", in.CaseAt, in.Reason, d.EvidenceDueAt(), due)
	}
}

func TestOpenACase(t *testing.T) {
	t.Run("D-17 has 7 days, and the network waits until its own 25 March is over", func(t *testing.T) {
		wantDates(t, about("goods_not_received", utc(time.March, 1, 9)), utc(time.March, 1, 9), "2026-01-01", utc(time.March, 26, 5), utc(time.March, 8, 9))
	})
	t.Run("the days count from when the network opened the case, and not from when we heard of it", func(t *testing.T) {
		heard := utc(time.March, 3, 16)
		wantDates(t, about("goods_not_received", utc(time.March, 1, 9)), heard, "2026-01-01", utc(time.March, 26, 5), utc(time.March, 8, 9))
		d, err := disputes.Open(about("goods_not_received", utc(time.March, 1, 9)), heard)
		if err != nil || !d.OpenedAt().Equal(heard) || !d.CaseAt().Equal(utc(time.March, 1, 9)) {
			t.Errorf("Open returned OpenedAt %v, CaseAt %v and the error %v; want %v, %v and none", d.OpenedAt(), d.CaseAt(), err, heard, utc(time.March, 1, 9))
		}
	})
	t.Run("details without that moment mean a case from right now", func(t *testing.T) {
		d, err := disputes.Open(acme(), opened)
		if err != nil || !d.CaseAt().Equal(opened) {
			t.Errorf("Open without a CaseAt returned CaseAt %v and the error %v; want %v and none", d.CaseAt(), err, opened)
		}
	})
	t.Run("a case from March keeps the rules of March, also when we open it in April", func(t *testing.T) {
		wantDates(t, about("processing_error", utc(time.March, 31, 15)), utc(time.April, 2, 10), "2026-01-01", utc(time.April, 13, 5), utc(time.April, 7, 15))
	})
	t.Run("the merchant's time ends early enough for us to pass the evidence on", func(t *testing.T) {
		// The network waits until the 14th. We need three days, so 7 days would be too many.
		wantDates(t, about("processing_error", utc(time.April, 5, 15)), utc(time.April, 5, 15), "2027-04-01", utc(time.April, 14, 5), utc(time.April, 11, 5))
	})
	t.Run("a reason that the network doesn't have is refused, and so is a typing mistake", func(t *testing.T) {
		for _, reason := range []string{"goods_not_recieved", "changed_my_mind", "Duplicate"} {
			_, err := disputes.Open(about(reason, opened), opened)
			wantFields(t, "Open with the reason "+reason, err, "reason")
		}
	})
	t.Run("a wrong reason doesn't hide what else is wrong", func(t *testing.T) {
		_, err := disputes.Open(disputes.Details{MerchantID: "M-4", AmountMinor: 4250, Currency: "ZZZ", Reason: "changed_my_mind"}, opened)
		wantFields(t, "Open with three mistakes", err, "payment_id", "currency", "reason")
	})
	t.Run("a case from tomorrow is refused, and a clock that runs a minute ahead does no harm", func(t *testing.T) {
		_, err := disputes.Open(about("duplicate", opened.AddDate(0, 0, 1)), opened)
		wantFields(t, "Open of a case from tomorrow", err, "case_opened_at")
		if _, err := disputes.Open(about("duplicate", opened.Add(time.Minute)), opened); err != nil {
			t.Errorf("Open of a case from one minute ahead returned the error %v; want none", err)
		}
	})
	t.Run("a case from before the oldest rules is refused", func(t *testing.T) {
		at := time.Date(2025, time.December, 31, 12, 0, 0, 0, time.UTC)
		_, err := disputes.Open(about("duplicate", at), at)
		wantFields(t, "Open of a case from 2025", err, "case_opened_at")
	})
	t.Run("news that comes so late that the merchant can't answer any more is refused", func(t *testing.T) {
		in, due := about("goods_not_received", opened), opened.AddDate(0, 0, 7)
		_, err := disputes.Open(in, due)
		wantFields(t, "Open at the moment when evidence is due", err, "case_opened_at")
		if _, err := disputes.Open(in, due.Add(-time.Minute)); err != nil {
			t.Errorf("Open one minute before evidence is due returned the error %v; want none", err)
		}
	})
	t.Run("under any rules and at any hour, a merchant has more than a day, and we have three", func(t *testing.T) {
		for _, edition := range rulebook.Network {
			for reason := range edition.Rules {
				for hour := range 14 * 24 { // two weeks, from the first hour of these rules on
					at := edition.From.Add(time.Duration(hour)*time.Hour + 59*time.Minute)
					d, err := disputes.Open(about(reason, at), at)
					if err != nil {
						t.Fatalf("Open of a case from %v about %s returned the error %v; want none", at, reason, err)
					}
					merchant, we := d.EvidenceDueAt().Sub(at), d.AnswerBy().Sub(d.EvidenceDueAt())
					if merchant <= 24*time.Hour || merchant > 7*24*time.Hour || we < 3*24*time.Hour {
						t.Fatalf("a case from %v about %s leaves the merchant %v and us %v; want between 1 and 7 days for the merchant, and at least 3 days for us", at, reason, merchant, we)
					}
				}
			}
		}
	})
}
