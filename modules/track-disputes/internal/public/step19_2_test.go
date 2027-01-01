package public_test

import (
	"encoding/json"
	"testing"
	"time"

	"meridian/internal/messaging/contracts"
	"meridian/internal/public"
)

var due = time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC)

// says compares an event with the JSON that others are to read.
func says(t *testing.T, what string, event any, want string) {
	t.Helper()
	got, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s. The outside reads\n  %s\nwant\n  %s", what, got, want)
	}
}

func TestTranslate(t *testing.T) {
	says(t, "D-17 was opened",
		public.Opened(contracts.DisputeOpened{
			DisputeID: "D-17", MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD",
			Reason: "goods_not_received", EvidenceDueAt: due, Version: 1,
		}),
		`{"dispute_id":"D-17","merchant_id":"M-4","round":1,"amount_cents":4250,"currency":"USD","answer_before":"2027-03-08T09:00:00Z"}`)
	says(t, "D-17 was opened a second time",
		public.OpenedAgain(contracts.SecondRoundOpened{
			DisputeID: "D-17", MerchantID: "M-4", AmountCents: 4250, Currency: "USD",
			Reason: "goods_not_received", EvidenceDueAt: due, Version: 5,
		}),
		`{"dispute_id":"D-17","merchant_id":"M-4","round":2,"amount_cents":4250,"currency":"USD","answer_before":"2027-03-08T09:00:00Z"}`)
	says(t, "The network decided for Acme in round 2",
		public.Decided(contracts.DisputeDecided{DisputeID: "D-17", MerchantID: "M-4", AmountCents: 4250, Currency: "USD", Round: 2, Won: true, Version: 7}),
		`{"dispute_id":"D-17","merchant_id":"M-4","round":2,"merchant_keeps_money":true,"how":"won"}`)
	says(t, "The network decided for the cardholder",
		public.Decided(contracts.DisputeDecided{DisputeID: "D-17", MerchantID: "M-4", Round: 1}),
		`{"dispute_id":"D-17","merchant_id":"M-4","round":1,"merchant_keeps_money":false,"how":"lost"}`)
	says(t, "Acme gave up",
		public.Accepted(contracts.DisputeAccepted{DisputeID: "D-17", MerchantID: "M-4", Round: 1}),
		`{"dispute_id":"D-17","merchant_id":"M-4","round":1,"merchant_keeps_money":false,"how":"accepted"}`)
}

// Until chapter 19, our own events didn't say which round they were about.
func TestOldEventWithoutRound(t *testing.T) {
	var old contracts.DisputeDecided
	if err := json.Unmarshal([]byte(`{"dispute_id":"D-3","merchant_id":"M-4","amount_cents":900,"currency":"USD","won":true}`), &old); err != nil {
		t.Fatal(err)
	}
	if got := public.Decided(old).Round; got != 1 {
		t.Errorf("an old event about D-3 names no round, and the outside reads round %d; want 1, because there's no round 0", got)
	}
}
