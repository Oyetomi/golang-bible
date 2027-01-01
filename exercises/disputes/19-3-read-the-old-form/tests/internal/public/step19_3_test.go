package public_test

import (
	"encoding/json"
	"testing"

	"meridian/internal/messaging"
	"meridian/internal/public"
)

func TestReadOpened(t *testing.T) {
	const (
		v1 = "event.public.dispute_opened_v1"
		v2 = "event.public.dispute_opened_v2"
	)
	want := public.DisputeOpenedV2{DisputeID: "D-17", MerchantID: "M-4", Round: 2, Amount: public.Money{Minor: 4250, Currency: "USD"}, AnswerBefore: due}
	for _, tc := range []struct{ name, subject, data string }{
		{"the newest form", v2, `{"dispute_id":"D-17","merchant_id":"M-4","round":2,"amount":{"minor":4250,"currency":"USD"},"answer_before":"2027-03-08T09:00:00Z"}`},
		{"the newest form, with a field that joined later", v2, `{"dispute_id":"D-17","merchant_id":"M-4","round":2,"amount":{"minor":4250,"currency":"USD"},"answer_before":"2027-03-08T09:00:00Z","urgent":true}`},
		{"the first form", v1, `{"dispute_id":"D-17","merchant_id":"M-4","round":2,"amount_cents":4250,"currency":"USD","answer_before":"2027-03-08T09:00:00Z"}`},
	} {
		got, err := public.ReadOpened(messaging.Message{ID: "m-1", Subject: tc.subject, Data: json.RawMessage(tc.data)})
		if err != nil || got != want {
			t.Errorf("%s:\n  %s\nwas read as %+v, err=%v\nwant %+v", tc.name, tc.data, got, err, want)
		}
	}
	for _, tc := range []struct{ name, subject, data string }{
		{"a third form, from a newer program", "event.public.dispute_opened_v3", `{"dispute_id":"D-17","amount":{"minor":4250,"currency":"USD"}}`},
		{"another event", "event.public.dispute_closed_v1", `{"dispute_id":"D-17","merchant_id":"M-4","round":2,"merchant_keeps_money":true,"how":"won"}`},
		{"the first form under the name of the second", v2, `{"dispute_id":"D-17","merchant_id":"M-4","round":2,"amount_cents":4250,"currency":"USD"}`},
		{"the second form under the name of the first", v1, `{"dispute_id":"D-17","merchant_id":"M-4","round":2,"amount":{"minor":4250,"currency":"USD"}}`},
		{"an amount without a currency", v2, `{"dispute_id":"D-17","amount":{"minor":4250}}`},
		{"half a message", v1, `{"dispute_id":"D-17","amou`},
	} {
		got, err := public.ReadOpened(messaging.Message{ID: "m-1", Subject: tc.subject, Data: json.RawMessage(tc.data)})
		if err == nil {
			t.Errorf("%s:\n  %s\nwas read as %+v without an error; want one, or somebody books %d cents", tc.name, tc.data, got, got.Amount.Minor)
			continue
		}
		if class := messaging.ClassOf(err); class != messaging.ClassMalformed {
			t.Errorf("%s: the error %q is %v; want malformed, because trying again changes nothing", tc.name, err, class)
		}
	}
}
