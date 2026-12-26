package main

import (
	"fmt"
	"strconv"
	"time"
)

// Notice is what the card network sends.
type Notice struct {
	CaseRef  string `json:"case_ref"`
	Stage    string `json:"stage"`
	St       string `json:"st"`
	Decision string `json:"decision"`
	RsnCd    string `json:"rsn_cd"`
	TxnAmt   string `json:"txn_amt"`
	Ccy      string `json:"ccy"`
	Acceptor string `json:"acceptor"`
	AcqRef   string `json:"acq_ref"`
	At       string `json:"at"`
	RspBy    string `json:"rsp_by"`
}

// amount returns the amount and the currency in our form.
func (n Notice) amount() (string, error) {
	thousandths, err := strconv.ParseInt(n.TxnAmt, 10, 64)
	if err != nil {
		return "", err
	}
	currency, ok := map[string]string{"840": "USD", "978": "EUR", "826": "GBP"}[n.Ccy]
	if !ok || thousandths%10 != 0 {
		return "", fmt.Errorf("amount %s %s", n.TxnAmt, n.Ccy)
	}
	return money(thousandths/10) + " " + currency, nil
}

// answerBy returns the moment when the last day is over.
func (n Notice) answerBy() (time.Time, error) {
	day, err := time.ParseInLocation("060102", n.RspBy, time.FixedZone("network time", -5*60*60))
	return day.AddDate(0, 0, 1).UTC(), err
}

func money(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }
