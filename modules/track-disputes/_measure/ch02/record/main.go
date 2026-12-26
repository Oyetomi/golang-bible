// Record sends a fixed list of requests to the API, at fixed times, and prints
// every answer in full. It uses only what the program had in chapter 1, so it
// runs in both versions and their output can be compared.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

const (
	open     = `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`
	evidence = `{"text":"courier record: delivered 20 February, signed for"}`
)

func main() {
	log.SetOutput(io.Discard)
	now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	api := httpapi.New(disputes.NewService(memstore.New(), func() time.Time { return now }))
	replace := func(old, new string) string { return strings.Replace(open, old, new, 1) }

	send(api, "GET", "/healthz", "")
	for _, body := range []string{
		open,
		replace("P-88", "P-89"),
		replace("goods_not_received", `<b>\"quoted\" & caf\u00e9</b>`),
		replace("4250", "0"),
		replace("4250", "-1"),
		replace("4250", "4250.0"),
		replace("4250", `"4250"`),
		replace("4250", "null"),
		replace("amount_cents", "amout_cents"),
		replace("merchant_id", "MERCHANT_ID"),
		replace("P-88", "  "),
		`{"merchant_id":"M-4"}`,
		`{}`, `null`, `[]`, ``, `{"merchant_id":`, open + open,
		replace("goods_not_received", strings.Repeat("x", 1<<20)),
	} {
		send(api, "POST", "/disputes", body)
	}
	send(api, "GET", "/disputes/D-1", "")
	send(api, "GET", "/disputes/D-99", "")
	for _, body := range []string{`{"text":"  "}`, `{}`, `{"txet":"a photo"}`, `{"text":7}`, evidence, evidence} {
		send(api, "POST", "/disputes/D-1/evidence", body)
	}
	send(api, "GET", "/disputes/D-1", "")
	send(api, "POST", "/disputes/D-99/evidence", evidence)
	now = now.Add(disputes.EvidenceWindow)
	send(api, "POST", "/disputes/D-1/evidence", evidence)
	send(api, "POST", "/disputes/D-2/evidence", evidence)
	send(api, "DELETE", "/disputes/D-1", "")
	send(api, "GET", "/nothing", "")

	broken := httpapi.New(disputes.NewService(brokenStore{}, time.Now))
	send(broken, "POST", "/disputes", open)
	send(broken, "GET", "/disputes/D-1", "")
	send(broken, "POST", "/disputes/D-1/evidence", evidence)
}

// send prints one request and its answer on one line.
func send(h http.Handler, method, path, body string) {
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(method, path, strings.NewReader(body)))
	if len(body) > 200 {
		body = body[:100] + "... and so on"
	}
	fmt.Printf("%s %s %s => %d %q %q\n", method, path, body, res.Code, res.Result().Header, res.Body)
}

type brokenStore struct{ disputes.Store }

func (brokenStore) Add(context.Context, disputes.Dispute) (disputes.Dispute, error) {
	return disputes.Dispute{}, errors.New("no storage")
}

func (brokenStore) Get(context.Context, string) (disputes.Dispute, error) {
	return disputes.Dispute{}, errors.New("no storage")
}
