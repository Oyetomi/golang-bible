package disputes_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// opened is the moment the disputes in these tests open.
var opened = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

// acme returns details with nothing wrong. Each test changes only the part it
// is about.
func acme() disputes.Details {
	return disputes.Details{
		MerchantID:  "M-4",
		PaymentID:   "P-88",
		AmountMinor: 4250,
		Currency:    "USD",
		Reason:      "goods_not_received",
	}
}

// wantFields checks that err names exactly these fields.
func wantFields(t *testing.T, call string, err error, want ...string) {
	t.Helper()
	invalid, ok := errors.AsType[*disputes.Error](err)
	if !ok || invalid.Kind != disputes.KindInvalid {
		t.Errorf("%s returned the error %v; want a *disputes.Error of the kind invalid that names %q", call, err, want)
		return
	}
	var got []string
	for _, f := range invalid.Fields {
		got = append(got, f.Field)
		if f.Message == "" {
			t.Errorf("%s names the field %q but doesn't say what is wrong with it", call, f.Field)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s returned an error that names %q; want %q", call, got, want)
	}
}

func TestOpen(t *testing.T) {
	t.Run("a new dispute keeps its details and needs evidence", func(t *testing.T) {
		in := acme()
		d, err := disputes.Open(in, opened)
		if err != nil {
			t.Fatalf("Open(%+v) returned the error %v; want none", in, err)
		}
		got := disputes.Details{
			MerchantID: d.MerchantID(), PaymentID: d.PaymentID(),
			AmountMinor: d.Amount().Minor(), Currency: d.Amount().Currency(), Reason: d.Reason(),
		}
		if got != in {
			t.Errorf("Open(%+v) returned a dispute with the details %+v; want the same details", in, got)
		}
		if d.Status() != disputes.NeedsEvidence {
			t.Errorf("a new dispute has the status %q; want %q", d.Status(), disputes.NeedsEvidence)
		}
		if !d.OpenedAt().Equal(opened) {
			t.Errorf("Open was told that it is %v, but OpenedAt is %v", opened, d.OpenedAt())
		}
	})
	t.Run("evidence is due 7 days after the dispute opens", func(t *testing.T) {
		d, err := disputes.Open(acme(), opened)
		if err != nil {
			t.Fatalf("Open returned the error %v; want none", err)
		}
		if want := time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC); !d.EvidenceDueAt().Equal(want) {
			t.Errorf("a dispute opened at %v has evidence due at %v; want %v", opened, d.EvidenceDueAt(), want)
		}
	})
	t.Run("one cent is enough for a dispute", func(t *testing.T) {
		in := acme()
		in.AmountMinor = 1
		if _, err := disputes.Open(in, opened); err != nil {
			t.Errorf("Open with an amount of 1 cent returned the error %v; want none", err)
		}
	})
	t.Run("an amount of zero or below is refused", func(t *testing.T) {
		for _, cents := range []int64{0, -1, -4250} {
			in := acme()
			in.AmountMinor = cents
			_, err := disputes.Open(in, opened)
			wantFields(t, fmt.Sprintf("Open with AmountMinor %d", cents), err, "amount_cents")
		}
	})
	t.Run("a missing merchant, payment, currency or reason is refused", func(t *testing.T) {
		refusesText(t, "")
	})
	t.Run("text made only of spaces counts as missing", func(t *testing.T) {
		refusesText(t, "   ")
	})
	t.Run("the error names every problem and not only the first", func(t *testing.T) {
		_, err := disputes.Open(disputes.Details{MerchantID: "M-4", Currency: " "}, opened)
		wantFields(t, `Open(Details{MerchantID: "M-4", Currency: " "})`, err, "payment_id", "amount_cents", "currency", "reason")
	})
}

// refusesText puts text in each text field in turn.
func refusesText(t *testing.T, text string) {
	t.Helper()
	for _, field := range []struct {
		name string
		set  func(*disputes.Details)
	}{
		{"merchant_id", func(in *disputes.Details) { in.MerchantID = disputes.MerchantID(text) }},
		{"payment_id", func(in *disputes.Details) { in.PaymentID = disputes.PaymentID(text) }},
		{"currency", func(in *disputes.Details) { in.Currency = text }},
		{"reason", func(in *disputes.Details) { in.Reason = text }},
	} {
		in := acme()
		field.set(&in)
		_, err := disputes.Open(in, opened)
		wantFields(t, "Open with "+field.name+` set to "`+text+`"`, err, field.name)
	}
}
