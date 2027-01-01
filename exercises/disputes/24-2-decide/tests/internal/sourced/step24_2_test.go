package sourced

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"meridian/internal/money"
)

// Each story has three parts: what has happened, what somebody wants, and what
// happens then. No database and no other object is needed.
func TestDecide(t *testing.T) {
	const day = 24 * time.Hour
	first := d17[0] // dispute opened, for $42.50

	for _, tc := range []struct {
		story   string
		given   []Event
		at      time.Time
		when    Command
		then    []Event
		refused error
	}{
		{"a new dispute gives the merchant seven days",
			nil, opened, OpenDispute{"M-4", "P-88", usd(4250), "goods_not_received"}, []Event{first}, nil},
		{"nobody can send evidence for a dispute that was never opened",
			nil, opened, SendEvidence{"courier record"}, nil, ErrNotFound},
		{"evidence before the due moment is accepted",
			d17[:1], due.Add(-time.Nanosecond), SendEvidence{"courier record"}, []Event{EvidenceSent{"courier record"}}, nil},
		{"evidence at the due moment is too late",
			d17[:1], due, SendEvidence{"courier record"}, nil, ErrTooLate},
		{"a dispute can be opened only once",
			d17[:1], opened, OpenDispute{"M-4", "P-88", usd(4250), "goods_not_received"}, nil, ErrNotNow},

		{"when time runs out without evidence, the dispute expires",
			d17[:1], due, ExpireDispute{}, []Event{DisputeExpired{}}, nil},
		{"a dispute doesn't expire before its due moment",
			d17[:1], due.Add(-time.Nanosecond), ExpireDispute{}, nil, ErrNotNow},
		{"when time runs out after the evidence came, nothing happens and nobody is refused",
			d17[:3], due, ExpireDispute{}, nil, nil},
		{"when time runs out on a dispute that has expired, nothing happens again",
			[]Event{first, DisputeExpired{}}, due.Add(day), ExpireDispute{}, nil, nil},

		{"a dispute that was won can open a second round",
			d17[:4], due.Add(20 * day), OpenSecondRound{secondDue}, []Event{SecondRoundOpened{secondDue}}, nil},
		{"a dispute that isn't won has no second round",
			d17[:3], due, OpenSecondRound{secondDue}, nil, ErrNotNow},
		{"there's no third round",
			append(d17[:6:6], DisputeWon{}), due.Add(40 * day), OpenSecondRound{due.Add(60 * day)}, nil, ErrNotNow},
		{"a second round whose due moment has passed is a mistake",
			d17[:4], secondDue, OpenSecondRound{secondDue}, nil, ErrInvalid},

		{"an early credit up to the whole amount is fine",
			d17[:2], opened, GiveEarlyCredit{usd(2250)}, []Event{EarlyCreditGiven{usd(2250)}}, nil},
		{"early credits can't add up to more than the amount",
			d17[:2], opened, GiveEarlyCredit{usd(2251)}, nil, ErrTooMuch},
		{"there's no early credit once the outcome is known",
			d17[:4], due, GiveEarlyCredit{usd(100)}, nil, ErrNotNow},
		{"an early credit of nothing is a mistake",
			d17[:1], opened, GiveEarlyCredit{usd(0)}, nil, ErrInvalid},
		{"an early credit in another currency is a mistake",
			d17[:1], opened, GiveEarlyCredit{euros(100)}, nil, ErrInvalid},
	} {
		t.Run(tc.story, func(t *testing.T) {
			got, err := Decide(Rebuild(Dispute{}, tc.given...), tc.when, tc.at)
			if !errors.Is(err, tc.refused) {
				t.Errorf("given %v, when %T: refused with %q; want %q", names(tc.given), tc.when, text(err), text(tc.refused))
			}
			if len(got) != len(tc.then) || len(got) > 0 && !reflect.DeepEqual(got, tc.then) {
				t.Errorf("given %v, when %T: then %+v; want %+v", names(tc.given), tc.when, got, tc.then)
			}
		})
	}
}

func euros(cents int64) money.Money {
	m, err := money.New(cents, "EUR")
	if err != nil {
		panic(err)
	}
	return m
}

func names(events []Event) []string {
	all := []string{}
	for _, e := range events {
		all = append(all, e.name())
	}
	return all
}

func text(err error) string {
	if err == nil {
		return "nothing"
	}
	return err.Error()
}
