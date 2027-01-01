package network

import (
	"encoding/json/v2"
	"fmt"
	"strconv"
	"time"
)

// Read says in our words what a notice means. When any part of it has no place
// among our words, Read returns a *TranslationError and no News. Half a translation
// would look like a whole one.
func Read(raw []byte) (News, error) {
	var n wire
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, fmt.Errorf("this isn't a notice of the card network: %w", err)
	}
	if n.ID == "" {
		return nil, missing("notice_id")
	}
	if n.CaseRef == "" {
		return nil, missing("case_ref")
	}
	ref := Ref{Case: n.CaseRef}
	switch n.Stage {
	case "1":
		ref.Round = 1
	case "2":
		ref.Round = 2
	default:
		return nil, unknown("stage", n.Stage)
	}
	at, err := when("at", "060102 1504", n.At)
	if err != nil {
		return nil, err
	}

	switch n.St {
	case "CHARGEBACK":
		return n.opened(ref, at)
	case "REBUTTED":
		return Confirmed{Ref: ref, At: at}, nil
	case "CLOSED":
		switch n.Decision {
		case "ACQ": // the acquirer keeps the money: that's our side
			return Decided{Ref: ref, Won: true, At: at}, nil
		case "ISS": // the issuer does
			return Decided{Ref: ref, Won: false, At: at}, nil
		case "WDR":
			return Withdrawn{Ref: ref, At: at}, nil
		}
		return nil, unknown("decision", n.Decision)
	}
	return nil, unknown("st", n.St)
}

func (n wire) opened(ref Ref, at time.Time) (News, error) {
	if n.Acceptor == "" {
		return nil, missing("acceptor")
	}
	if n.AcqRef == "" {
		return nil, missing("acq_ref")
	}
	reason, ok := reasons[n.RsnCd]
	if !ok {
		return nil, unknown("rsn_cd", n.RsnCd)
	}
	currency, ok := currencies[n.Ccy]
	if !ok {
		return nil, unknown("ccy", n.Ccy)
	}
	minor, err := cents(n.TxnAmt)
	if err != nil {
		return nil, err
	}
	amount, err := NewAmount(minor, currency)
	if err != nil {
		return nil, err
	}
	lastDay, err := when("rsp_by", "060102", n.RspBy)
	if err != nil {
		return nil, err
	}
	return Opened{
		Ref:        ref,
		MerchantID: MerchantID(n.Acceptor),
		PaymentID:  PaymentID(n.AcqRef),
		Amount:     amount,
		Reason:     reason,
		At:         at,
		AnswerBy:   lastDay.AddDate(0, 0, 1), // the day counts to its end
	}, nil
}

// cents reads an amount. The network counts in thousandths, because some
// currencies have three decimals. Ours have two, so the last digit has to be 0.
func cents(txnAmt string) (int64, error) {
	thousandths, err := strconv.ParseUint(txnAmt, 10, 63)
	if err != nil || len(txnAmt) != 12 {
		return 0, &TranslationError{Field: "txn_amt", Value: txnAmt, Why: "isn't an amount of twelve digits"}
	}
	if thousandths == 0 || thousandths%10 != 0 {
		return 0, &TranslationError{Field: "txn_amt", Value: txnAmt, Why: "isn't a number of whole cents above zero"}
	}
	return int64(thousandths / 10), nil
}
