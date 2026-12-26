package disputes_test

import (
	"reflect"
	"testing"

	"meridian/internal/disputes"
)

func TestOneWayIn(t *testing.T) {
	t.Run("no other package can reach a field of a Dispute", func(t *testing.T) {
		kind := reflect.TypeFor[disputes.Dispute]()
		for i := range kind.NumField() {
			if f := kind.Field(i); f.IsExported() {
				t.Errorf("Dispute has the field %s with a capital letter, so every package can change it", f.Name)
			}
		}
	})
	t.Run("the amount of a dispute knows its currency", func(t *testing.T) {
		for currency, want := range map[string]string{"USD": "42.50 USD", "JPY": "4250 JPY", "KWD": "4.250 KWD"} {
			in := acme()
			in.Currency = currency
			d, err := disputes.Open(in, opened)
			if err != nil || d.Amount().String() != want {
				t.Errorf("Open with 4250 %s returned a dispute about %s and the error %v; want %s", currency, d.Amount(), err, want)
			}
		}
	})
	t.Run("a currency that isn't on the list is refused, and the error names the field", func(t *testing.T) {
		for _, currency := range []string{"ZZZ", "usd", "US dollars", "BGN"} {
			in := acme()
			in.Currency = currency
			_, err := disputes.Open(in, opened)
			wantFields(t, "Open with the currency "+currency, err, "currency")
		}
	})
	t.Run("a wrong currency doesn't hide what else is wrong", func(t *testing.T) {
		_, err := disputes.Open(disputes.Details{PaymentID: "P-88", AmountMinor: -4250, Currency: "ZZZ", Reason: " "}, opened)
		wantFields(t, "Open with four mistakes", err, "merchant_id", "currency", "amount_cents", "reason")
	})
	t.Run("each field is named once", func(t *testing.T) {
		in := acme()
		in.Currency = " "
		_, err := disputes.Open(in, opened)
		wantFields(t, "Open without a currency", err, "currency")
	})
	t.Run("whoever gets an error gets no half-finished dispute", func(t *testing.T) {
		in := acme()
		in.AmountMinor = -4250
		if d, err := disputes.Open(in, opened); err == nil || !reflect.ValueOf(d).IsZero() {
			t.Errorf("Open with an amount below zero returned the error %v and a dispute of %q about %s; want an error and the empty dispute", err, d.MerchantID(), d.Amount())
		}
	})
}
