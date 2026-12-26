// Request asks one version of the program to open disputes and to read them, and
// prints how many nanoseconds each request took on average. The requests don't go
// over a network, only through the web layer, the rules and a store.
//
// It uses only what the programs of chapter 5 and of chapter 8 have in common.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
)

const newDispute = `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`

func main() {
	log.SetFlags(0)
	n := flag.Int("n", 20_000, "requests of each kind in memory")
	slow := flag.Int("slow", 2_000, "requests of each kind with Postgres")
	flag.Parse()

	measure("memory", memstore.New(), *n)

	ctx := context.Background()
	address, remove, err := pgtest.Open(ctx)
	check(err)
	pool, err := pgxpool.New(ctx, address)
	check(err)
	check(pgstore.Migrate(ctx, pool))
	measure("postgres", pgstore.New(pool), *slow)
	pool.Close()
	check(remove())
}

func measure(name string, store disputes.Store, n int) {
	token, entry := httpapi.NewToken("staff")
	tokens, err := httpapi.ParseTokens(entry)
	check(err)
	h := httpapi.New(disputes.NewService(store, time.Now), tokens, slog.New(slog.DiscardHandler))
	send := func(method, path, body string, want int) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want {
			log.Fatalf("%s %s answered %d: %s", method, path, res.Code, res.Body)
		}
	}
	each := func(do func()) time.Duration {
		for range n / 10 { // the first ones are slower, so they don't count
			do()
		}
		start := time.Now()
		for range n {
			do()
		}
		return time.Since(start) / time.Duration(n)
	}
	fmt.Println(name, "open", each(func() { send("POST", "/disputes", newDispute, http.StatusCreated) }).Nanoseconds())
	fmt.Println(name, "read", each(func() { send("GET", "/disputes/D-1", "", http.StatusOK) }).Nanoseconds())
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
