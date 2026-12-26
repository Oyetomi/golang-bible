// Session sends one request for every answer the API can give, and prints them.
//
// It serves the same handlers, service and store as cmd/disputesd, over real
// HTTP. Only the clock differs: this one stands still until the program moves it,
// so "too late" doesn't take 7 days. The real program has no such setting.
package main

import (
	"fmt"
	"log"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/measure/program"
)

func main() {
	var now atomic.Pointer[time.Time]
	set := func(t time.Time) {
		now.Store(&t)
		fmt.Printf("-- the clock says %s\n\n", t.Format("Monday 2 January 2006, 15:04:05 MST"))
	}
	service := disputes.NewService(memstore.New(), func() time.Time { return *now.Load() })
	srv := httptest.NewServer(httpapi.New(service))
	defer srv.Close()
	call := func(method, path, body string) {
		status, answer, err := program.Call(srv.Client(), method, srv.URL+path, body)
		if err != nil {
			log.Fatal(err)
		}
		program.Print(os.Stdout, method, path, body, status, answer)
	}

	opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	set(opened)
	call("POST", "/disputes", program.NewDispute)
	call("GET", "/disputes/D-1", "")
	call("POST", "/disputes/D-1/evidence", `{"text":"courier record: delivered 20 February to 14 Harbour Street, Flat 3, signed for"}`)
	call("POST", "/disputes/D-1/evidence", `{"text":"a clearer photo of the signature"}`)
	call("POST", "/disputes", `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":0,"currency":"USD","reason":"goods_not_received"}`)
	call("POST", "/disputes", `{"merchant_id":"M-4","payment_id":"P-88","amout_cents":4250,"currency":"USD","reason":"goods_not_received"}`)
	call("GET", "/disputes/D-99", "")
	call("POST", "/disputes", `{"merchant_id":"M-4","payment_id":"P-91","amount_cents":1800,"currency":"USD","reason":"charged_twice"}`)
	set(opened.Add(disputes.EvidenceWindow))
	call("POST", "/disputes/D-2/evidence", `{"text":"two separate orders, 1041 and 1042, paid one by one"}`)
	call("GET", "/disputes/D-2", "")
}
