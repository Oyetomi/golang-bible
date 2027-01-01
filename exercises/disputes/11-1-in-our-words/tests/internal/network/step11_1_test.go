package network_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"meridian/internal/network"
)

// newCase is the notice that became dispute D-17, as the card network sent it.
const newCase = `{"notice_id":"N-70211","st":"CHARGEBACK","case_ref":"88-1042","stage":"1","rsn_cd":"31","txn_amt":"000000042500","ccy":"840","acceptor":"M-4","acq_ref":"P-88","rsp_by":"270325","at":"270301 0400"}`

// closed is a notice about the end of the same case, with a decision of your choice.
func closed(decision string) string {
	return `{"notice_id":"N-70950","st":"CLOSED","decision":"` + decision + `","case_ref":"88-1042","stage":"1","at":"270412 1130"}`
}

func mustAmount(minor int64, currency string) network.Amount {
	a, err := network.NewAmount(minor, currency)
	if err != nil {
		panic(err)
	}
	return a
}

var d17 = network.Opened{
	Ref:        network.Ref{Case: "88-1042", Round: 1},
	MerchantID: "M-4", PaymentID: "P-88", Amount: mustAmount(4250, "USD"), Reason: "goods_not_received",
	At:       time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC),
	AnswerBy: time.Date(2027, time.March, 26, 5, 0, 0, 0, time.UTC), // the end of 25 March, five hours behind UTC
}

func TestRead(t *testing.T) {
	april := time.Date(2027, time.April, 12, 16, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, notice string
		want         network.News
	}{
		{"a chargeback is a round that begins, in our words", newCase, d17},
		{"the second stage of a case is round 2", strings.Replace(newCase, `"stage":"1"`, `"stage":"2"`, 1), secondRound()},
		{"a parcel that wasn't at the collection point wasn't received either", strings.Replace(newCase, `"31"`, `"33"`, 1), d17},
		{"decided for the acquirer: the merchant has won", closed("ACQ"), network.Decided{Ref: d17.Ref, Won: true, At: april}},
		{"decided for the issuer: the merchant has lost", closed("ISS"), network.Decided{Ref: d17.Ref, Won: false, At: april}},
		{"taken back by the cardholder: nobody has lost", closed("WDR"), network.Withdrawn{Ref: d17.Ref, At: april}},
		{"the network has our evidence: nothing is decided yet",
			`{"notice_id":"N-70300","st":"REBUTTED","case_ref":"88-1042","stage":"1","at":"270305 0610"}`,
			network.Confirmed{Ref: d17.Ref, At: time.Date(2027, time.March, 5, 11, 10, 0, 0, time.UTC)}},
		{"a field that we have never heard of changes nothing", strings.Replace(newCase, `{`, `{"mood":"cloudy",`, 1), d17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := network.Read([]byte(tc.notice))
			if err != nil {
				t.Fatalf("Read returned the error %q, want %s\nthe notice: %s", err, inWords(tc.want), tc.notice)
			}
			if inWords(got) != inWords(tc.want) {
				t.Errorf("Read = %s\n           want %s\nthe notice: %s", inWords(got), inWords(tc.want), tc.notice)
			}
		})
	}
}

func TestReadNeverGuesses(t *testing.T) {
	for _, tc := range []struct{ name, old, new, field, value string }{
		{"a reason that we don't know", `"rsn_cd":"31"`, `"rsn_cd":"77"`, "rsn_cd", "77"},
		{"a currency that we don't know", `"ccy":"840"`, `"ccy":"392"`, "ccy", "392"},
		{"a status that we don't know", `"st":"CHARGEBACK"`, `"st":"PARKED"`, "st", "PARKED"},
		{"a stage that we don't know", `"stage":"1"`, `"stage":"3"`, "stage", "3"},
		{"half a cent isn't rounded away", `000000042500`, `000000042505`, "txn_amt", "000000042505"},
		{"an amount of nothing", `000000042500`, `000000000000`, "txn_amt", "000000000000"},
		{"an amount with a decimal point", `000000042500`, `42.50`, "txn_amt", "42.50"},
		{"a time in another form isn't the year 1", `270301 0400`, `2027-03-01T04:00`, "at", "2027-03-01T04:00"},
		{"a last day in another form isn't the year 1", `270325`, `25 March`, "rsp_by", "25 March"},
		{"a field with a new name counts as missing", `"case_ref"`, `"case_number"`, "case_ref", ""},
		{"no id, so nobody could acknowledge it", `"notice_id":"N-70211",`, ``, "notice_id", ""},
		{"no merchant", `"acceptor":"M-4",`, ``, "acceptor", ""},
		{"no payment", `"acq_ref":"P-88",`, ``, "acq_ref", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refused(t, strings.Replace(newCase, tc.old, tc.new, 1), tc.field, tc.value)
		})
	}
	t.Run("a decision that we don't know is neither won nor lost", func(t *testing.T) {
		refused(t, closed("SPLIT"), "decision", "SPLIT")
	})
}

// refused checks that Read gives no news, and names what it can't translate.
func refused(t *testing.T, notice, field, value string) {
	t.Helper()
	got, err := network.Read([]byte(notice))
	if err == nil {
		t.Fatalf("Read = %s\nwant no news, and a *TranslationError about %s %q", inWords(got), field, value)
	}
	if got != nil {
		t.Errorf("Read returned an error and news as well: %s", inWords(got))
	}
	e, ok := errors.AsType[*network.TranslationError](err)
	if !ok {
		t.Fatalf("Read returned the error %q (%T), want a *TranslationError", err, err)
	}
	if e.Field != field || e.Value != value || e.Why == "" {
		t.Errorf("the error is about %s %q (why: %q), want %s %q and a reason why", e.Field, e.Value, e.Why, field, value)
	}
}

func secondRound() network.Opened {
	o := d17
	o.Round = 2
	return o
}

// inWords writes news out with its type and its fields.
func inWords(n network.News) string {
	return strings.TrimPrefix(fmt.Sprintf("%T%+v", n, n), "network.")
}
