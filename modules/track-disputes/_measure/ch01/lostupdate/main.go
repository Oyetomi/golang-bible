// Lostupdate counts how often one person's evidence wipes out another's.
//
// For each try it opens a dispute, and then Ana and Ben send different evidence
// for it at the same moment. The right result is one 200 and one 409. When both
// get 200, both were told that their evidence was kept, but only one text is.
//
// The server is the same handlers, service and store as cmd/disputesd, in this
// process, over real HTTP on 127.0.0.1.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/measure/program"
)

// slowSave waits before each Save, between the service's Get and its Save. It
// stands in for the trip to a database. It exists only in this measurement.
type slowSave struct {
	disputes.Store
	delay time.Duration
}

func (s slowSave) Save(ctx context.Context, d disputes.Dispute) error {
	time.Sleep(s.delay)
	return s.Store.Save(ctx, d)
}

func main() {
	runs := flag.Int("runs", 5, "how many runs")
	tries := flag.Int("tries", 20000, "disputes in each run")
	delay := flag.Duration("delay", 0, "extra wait between Get and Save; not in the real program")
	flag.Parse()

	fmt.Printf("race detector: %s\n", map[bool]string{true: "on", false: "off"}[raceDetector])
	if *delay > 0 {
		fmt.Printf("ADDED DELAY: %v between Get and Save. The real program doesn't have it.\n", *delay)
	} else {
		fmt.Println("added delay: none")
	}
	fmt.Printf("\n%4s %8s %18s %26s %12s\n", "run", "tries", "one 200, one 409", "both 200, one text gone", "share")
	lost, all := 0, 0
	for run := range *runs {
		n := measure(*tries, *delay)
		fmt.Printf("%4d %8d %18d %26d %11.3f%%\n", run+1, *tries, *tries-n, n, 100*float64(n)/float64(*tries))
		lost, all = lost+n, all+*tries
	}
	fmt.Printf("%4s %8d %18d %26d %11.3f%%\n", "all", all, all-lost, lost, 100*float64(lost)/float64(all))
}

// measure returns how many of the tries lost an evidence text.
func measure(tries int, delay time.Duration) (lost int) {
	var store disputes.Store = memstore.New()
	if delay > 0 {
		store = slowSave{store, delay}
	}
	srv := httptest.NewServer(httpapi.New(disputes.NewService(store, time.Now)))
	defer srv.Close()
	desk, ana, ben := newPerson("desk"), newPerson("Ana"), newPerson("Ben")

	for range tries {
		id := desk.send("POST", srv.URL+"/disputes", program.NewDispute, 201).ID
		url := srv.URL + "/disputes/" + id
		start := make(chan struct{})
		var wg sync.WaitGroup
		for _, p := range []*person{ana, ben} {
			wg.Go(func() {
				<-start
				p.status, p.answer = p.call("POST", url+"/evidence", `{"text":"from `+p.name+`"}`)
			})
		}
		close(start) // both go at once
		wg.Wait()

		kept := desk.send("GET", url, "", 200).Evidence
		switch {
		case ana.status == 200 && ben.status == 409 && kept == "from Ana":
		case ana.status == 409 && ben.status == 200 && kept == "from Ben":
		case ana.status == 200 && ben.status == 200 && (kept == "from Ana" || kept == "from Ben"):
			lost++
		default:
			log.Fatalf("%s: Ana got %d %s, Ben got %d %s, kept is %q", id, ana.status, ana.answer, ben.status, ben.answer, kept)
		}
	}
	return lost
}

// A person has a connection of their own, as two people at two desks have.
type person struct {
	name   string
	client http.Client
	status int
	answer string
}

func newPerson(name string) *person {
	return &person{name: name, client: http.Client{Transport: &http.Transport{}}}
}

func (p *person) call(method, url, body string) (int, string) {
	status, answer, err := program.Call(&p.client, method, url, body)
	if err != nil {
		log.Fatal(err)
	}
	return status, answer
}

// send makes a call that has to succeed and returns the dispute.
func (p *person) send(method, url, body string, want int) (d disputes.Dispute) {
	status, answer := p.call(method, url, body)
	if err := json.NewDecoder(strings.NewReader(answer)).Decode(&d); err != nil || status != want {
		log.Fatalf("%s %s answered %d %s; want %d", method, url, status, answer, want)
	}
	return d
}
