package network

import (
	"encoding/json/v2"
	"fmt"
	"strconv"
)

// Read says in our words what a notice means.
//
// This is a draft. It was written with the notice about D-17 on the screen, and for
// that one it's right.
func Read(raw []byte) (News, error) {
	var n wire
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, fmt.Errorf("this isn't a notice of the card network: %w", err)
	}
	ref := Ref{Case: n.CaseRef, Round: 1}
	if n.Stage != "1" {
		ref.Round = 2
	}
	at, _ := when("at", "060102 1504", n.At)

	if n.St == "CHARGEBACK" {
		thousandths, _ := strconv.ParseInt(n.TxnAmt, 10, 64)
		lastDay, _ := when("rsp_by", "060102", n.RspBy)
		amt, _ := NewAmount(thousandths/10, currencies[n.Ccy])
		return Opened{
			Ref:        ref,
			MerchantID: MerchantID(n.Acceptor),
			PaymentID:  PaymentID(n.AcqRef),
			Amount:     amt,
			Reason:     reasons[n.RsnCd],
			At:         at,
			AnswerBy:   lastDay.AddDate(0, 0, 1), // the day counts to its end
		}, nil
	}
	return Decided{Ref: ref, Won: n.Decision == "ACQ", At: at}, nil
}
