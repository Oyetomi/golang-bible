package httpapi_test

import (
	"reflect"
	"strings"
	"testing"

	"meridian/internal/disputes"
)

func TestWire(t *testing.T) {
	// These answers were recorded from the program of chapter 1. Chapter 4 added the
	// version at the end, chapter 9 the early credits after it, and chapter 10 the rules
	// and the round after those. Everything before them is still the same.
	const (
		rules   = `,"case_opened_at":"2027-03-01T09:00:00Z","rules_from":"2026-01-01","evidence_wanted":["a courier record","a signature"],"round":1}`
		opened  = `{"id":"D-1","merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received","status":"needs_evidence","opened_at":"2027-03-01T09:00:00Z","evidence_due_at":"2027-03-08T09:00:00Z","version":1` + rules
		sent    = `{"id":"D-1","merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received","status":"evidence_sent","opened_at":"2027-03-01T09:00:00Z","evidence_due_at":"2027-03-08T09:00:00Z","evidence":"` + delivered + `","version":2` + rules
		invalid = `{"code":"validation_failed","message":"some fields are not valid","fields":[{"field":"payment_id","message":"is missing"},{"field":"amount_cents","message":"must be above zero"}]}`
		again   = `{"code":"already_sent","message":"evidence was already sent for this dispute"}`
	)
	wantBytes := func(t *testing.T, got answer, want string) {
		t.Helper()
		if got.raw != want {
			t.Errorf("%v\nwant these bytes:\n%s", got, want)
		}
	}
	d := newDesk()
	t.Run("a new dispute looks as it did before, without the name evidence", func(t *testing.T) {
		wantBytes(t, call(d, "POST", "/disputes", newDispute), opened)
	})
	t.Run("a dispute with evidence looks as it did before", func(t *testing.T) {
		wantBytes(t, call(d, "POST", "/disputes/D-1/evidence", evidence), sent)
		wantBytes(t, call(d, "GET", "/disputes/D-1", ""), sent)
	})
	t.Run("early credits stand at the end, and while there are none the name is left out", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-1/early-credits", `{"id": "F-301", "amount_cents": 2000, "currency": "USD"}`)
		before := strings.TrimSuffix(opened, `"version":1`+rules)
		wantBytes(t, call(d, "GET", "/disputes/D-1", ""),
			before+`"version":2,"early_credits":[{"id":"F-301","amount_cents":2000,"given_at":"2027-03-01T09:00:00Z"}]`+rules)
		wantBytes(t, callWith(d, bearer(acmeToken), "GET", "/disputes/D-1", ""),
			before+`"version":2,"early_credits":[{"amount_cents":2000,"given_at":"2027-03-01T09:00:00Z"}]`+rules)
	})
	t.Run("refusals look as they did before", func(t *testing.T) {
		wantBytes(t, call(d, "POST", "/disputes", `{"merchant_id": "M-4", "currency": "USD", "reason": "goods_not_received"}`), invalid)
		wantBytes(t, call(d, "POST", "/disputes/D-1/evidence", evidence), again)
	})
	t.Run("the rules' own types carry no JSON names", func(t *testing.T) {
		for _, kind := range []reflect.Type{reflect.TypeFor[disputes.Dispute](), reflect.TypeFor[disputes.Details](), reflect.TypeFor[disputes.FieldError](), reflect.TypeFor[disputes.EarlyCredit](), reflect.TypeFor[disputes.CreditDetails](), reflect.TypeFor[disputes.PastRound]()} {
			for i := range kind.NumField() {
				if f := kind.Field(i); f.Tag != "" {
					t.Errorf("%v.%s has the tag `%s`; the names in the JSON belong to package api", kind, f.Name, f.Tag)
				}
			}
		}
	})
}
