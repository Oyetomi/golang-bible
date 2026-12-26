package network

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// rebuttal is what the network calls an acquirer's answer to a chargeback.
type rebuttal struct {
	Stage string `json:"stage"`
	Stmt  string `json:"stmt"`
}

// receipt is what the network says when it gets one. ACCEPTED means that the
// rebuttal has arrived. It doesn't mean that anybody believes it.
type receipt struct {
	Rslt string `json:"rslt"`
	Rcpt string `json:"rcpt"`
	Rcvd string `json:"rcvd"` // yymmdd hhmm, network time
}

// PassOn gives the merchant's evidence for one round to the network, and writes
// down that the network has it. After an error, call it again with the same
// arguments: the network keeps the first evidence, however often it comes.
func (l *Layer) PassOn(ctx context.Context, ref Ref, evidence string) (PassedOn, error) {
	if p, ok, err := l.records.Find(ctx, ref); err != nil || ok {
		return p, err
	}
	round := strconv.Itoa(ref.Round)
	path := "/cases/" + url.PathEscape(ref.Case) + "/rebuttals"
	// The key names the round. A new key for each try would make each try a new
	// request, and that is no key at all.
	key := ref.Case + "/" + round
	var got receipt
	if err := l.client.call(ctx, http.MethodPost, path, key, rebuttal{Stage: round, Stmt: evidence}, &got); err != nil {
		return PassedOn{}, err
	}
	if got.Rslt != "ACCEPTED" {
		return PassedOn{}, unknown("rslt", got.Rslt)
	}
	at, err := when("rcvd", "060102 1504", got.Rcvd)
	if err != nil {
		return PassedOn{}, err
	}
	p := PassedOn{Ref: ref, At: at, Receipt: got.Rcpt}
	return p, l.records.Keep(ctx, p)
}
