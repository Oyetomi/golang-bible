// Lostupdate is the program of chapter 1 again, on the system of chapter 4.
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
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
	"meridian/measure/program"
	"meridian/measure/stores"
)

func main() {
	runs := flag.Int("runs", 5, "how many runs of each kind")
	tries := flag.Int("tries", 20000, "disputes in each run in memory")
	pgtries := flag.Int("pgtries", 2000, "disputes in each run in Postgres")
	flag.Parse()
	if err := compare(*runs, *tries, *pgtries); err != nil {
		log.Fatal(err)
	}
}

func compare(runs, tries, pgtries int) (err error) {
	ctx := context.Background()
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("disputes")
	if err != nil {
		return err
	}
	cfg, err := pgxpool.ParseConfig(address)
	if err != nil {
		return err
	}
	cfg.MaxConns = 10 // as in cmd/disputesd
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}
	for _, kind := range []struct {
		name  string
		tries int
		open  func() disputes.Store
	}{
		{"memory, with Update", tries, func() disputes.Store { return memstore.New() }},
		{"Postgres, as in chapter 3: read, decide, write", pgtries, func() disputes.Store { return &stores.Unlocked{Store: pgstore.New(pool), Pool: pool} }},
		{"Postgres, with Update", pgtries, func() disputes.Store { return pgstore.New(pool) }},
	} {
		fmt.Printf("%s\n%4s %8s %18s %26s %12s\n", kind.name, "run", "tries", "one 200, one 409", "both 200, one text gone", "share")
		lost, all := 0, 0
		for run := range runs {
			n := measure(kind.open(), kind.tries)
			fmt.Printf("%4d %8d %18d %26d %11.3f%%\n", run+1, kind.tries, kind.tries-n, n, 100*float64(n)/float64(kind.tries))
			lost, all = lost+n, all+kind.tries
		}
		fmt.Printf("%4s %8d %18d %26d %11.3f%%\n\n", "all", all, all-lost, lost, 100*float64(lost)/float64(all))
	}
	return nil
}

// measure returns how many of the tries lost an evidence text.
func measure(store disputes.Store, tries int) (lost int) {
	staff, entry := httpapi.NewToken("staff")
	acme, acmeEntry := httpapi.NewToken("M-4")
	tokens, err := httpapi.ParseTokens(entry + "," + acmeEntry)
	if err != nil {
		log.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(disputes.NewService(store, time.Now), tokens))
	defer srv.Close()
	desk, ana, ben := newPerson("desk", staff), newPerson("Ana", acme), newPerson("Ben", acme)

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
	name, token string
	client      http.Client
	status      int
	answer      string
}

func newPerson(name, token string) *person {
	return &person{name: name, token: token, client: http.Client{Transport: &http.Transport{}}}
}

func (p *person) call(method, url, body string) (int, string) {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		log.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	res, err := p.client.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		log.Fatal(err)
	}
	return res.StatusCode, string(answer)
}

// send makes a call that has to succeed and returns the dispute.
func (p *person) send(method, url, body string, want int) (d disputes.Dispute) {
	status, answer := p.call(method, url, body)
	if err := json.Unmarshal([]byte(answer), &d); err != nil || status != want {
		log.Fatalf("%s %s answered %d %s; want %d", method, url, status, answer, want)
	}
	return d
}
