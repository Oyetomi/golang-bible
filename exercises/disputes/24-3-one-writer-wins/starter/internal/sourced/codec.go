package sourced

import (
	"encoding/json"
	"fmt"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// These are the shapes of the events in the table. They're apart from the Go types,
// because rows that were written years ago still have them.
type (
	openedData struct {
		MerchantID    string    `json:"merchant_id"`
		PaymentID     string    `json:"payment_id"`
		AmountCents   int64     `json:"amount_cents"`
		Currency      string    `json:"currency"`
		Reason        string    `json:"reason"`
		EvidenceDueAt time.Time `json:"evidence_due_at,omitzero"` // since form 2
	}
	evidenceData struct {
		Text string `json:"text"`
	}
	creditData struct {
		AmountCents int64  `json:"amount_cents"`
		Currency    string `json:"currency"`
	}
	roundData struct {
		EvidenceDueAt time.Time `json:"evidence_due_at"`
	}
)

// openedFrom1 turns form 1 of dispute_opened into form 2. Form 1 didn't say when
// evidence was due, because that was always 7 days later. It was the rule when
// those events happened, so it's right for them, whatever the rule is today.
func openedFrom1(old openedData, at time.Time) openedData {
	old.EvidenceDueAt = at.Add(7 * 24 * time.Hour)
	return old
}

// encode returns the newest form of e.
func encode(e Event) (form int, data []byte, err error) {
	form = 1
	var v any = struct{}{} // most events need no details
	switch e := e.(type) {
	case DisputeOpened:
		form = 2
		v = openedData{string(e.Merchant), string(e.Payment), e.Amount.Minor(), e.Amount.Currency(), e.Reason, e.EvidenceDueAt}
	case EvidenceSent:
		v = evidenceData{e.Text}
	case EarlyCreditGiven:
		v = creditData{e.Amount.Minor(), e.Amount.Currency()}
	case SecondRoundOpened:
		v = roundData{e.EvidenceDueAt}
	}
	data, err = json.Marshal(v)
	return form, data, err
}

// decode turns a row back into an event, whichever form it has.
func decode(name string, form int, data []byte, at time.Time) (Event, error) {
	switch name {
	case "dispute_opened":
		var v openedData
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		if form == 1 {
			v = openedFrom1(v, at)
		}
		amount, err := money.New(v.AmountCents, v.Currency)
		return DisputeOpened{disputes.MerchantID(v.MerchantID), disputes.PaymentID(v.PaymentID), amount, v.Reason, v.EvidenceDueAt}, err
	case "evidence_sent":
		var v evidenceData
		err := json.Unmarshal(data, &v)
		return EvidenceSent{v.Text}, err
	case "early_credit_given":
		var v creditData
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		amount, err := money.New(v.AmountCents, v.Currency)
		return EarlyCreditGiven{amount}, err
	case "second_round_opened":
		var v roundData
		err := json.Unmarshal(data, &v)
		return SecondRoundOpened{v.EvidenceDueAt}, err
	case "dispute_accepted":
		return DisputeAccepted{}, nil
	case "dispute_expired":
		return DisputeExpired{}, nil
	case "dispute_won":
		return DisputeWon{}, nil
	case "dispute_lost":
		return DisputeLost{}, nil
	}
	return nil, fmt.Errorf("this program doesn't know the event %q", name)
}
