// Callout opens thirty second rounds at the same moment, with a Postgres and a pool of ten
// connections. The rules come from another program, which takes 200 milliseconds to answer.
// Once every change asks it from inside of Update, and once before it.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

const (
	rounds = 30
	answer = 200 * time.Millisecond
	runs   = 7
)

var (
	staff  = disputes.Caller{Staff: true}
	opened = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	second = time.Date(2027, time.April, 2, 9, 0, 0, 0, time.UTC)
)

func main() {
	log.SetFlags(0)
	ctx := context.Background()
	server, err := pgserver.New()
	check(err)
	defer func() { check(server.Close()) }()
	pool, err := server.Pool(ctx, 0)
	check(err)
	defer pool.Close()
	store := pgstore.New(pool)

	// The network's rule book, as a program somewhere else.
	book := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(answer)
		fmt.Fprint(w, "10")
	}))
	defer book.Close()
	ask := func() error {
		res, err := http.Get(book.URL)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
		return err
	}

	fmt.Printf("%d second rounds at the same moment, 10 connections, the rule book answers after %v\n", rounds, answer)
	fmt.Printf("median of %d runs, and the range\n\n", runs)
	for _, way := range []struct {
		name string
		open func(id disputes.ID) error
	}{
		{"asks inside of Update", func(id disputes.ID) error {
			_, err := store.Update(ctx, staff, id, func(d *disputes.Dispute) error {
				if err := ask(); err != nil {
					return err
				}
				return d.OpenSecondRound(second, second)
			})
			return err
		}},
		{"asks before Update", func(id disputes.ID) error {
			if err := ask(); err != nil {
				return err
			}
			_, err := store.Update(ctx, staff, id, func(d *disputes.Dispute) error { return d.OpenSecondRound(second, second) })
			return err
		}},
	} {
		var all, reading, same []time.Duration
		for range runs {
			ids := make([]disputes.ID, rounds)
			for i := range ids {
				ids[i] = won(ctx, store)
			}
			other, err := store.Add(ctx, open())
			check(err)
			var wg sync.WaitGroup
			start := time.Now()
			for _, id := range ids {
				wg.Go(func() { check(way.open(id)) })
			}
			time.Sleep(20 * time.Millisecond) // now all thirty are on their way
			wg.Go(func() {
				begin := time.Now()
				_, err := store.Get(ctx, disputes.Caller{MerchantID: "M-4"}, other.ID())
				check(err)
				reading = append(reading, time.Since(begin))
			})
			wg.Wait()
			all = append(all, time.Since(start))

			// And one dispute alone, while finance wants to give a credit for it.
			id := won(ctx, store)
			wg.Go(func() { check(way.open(id)) })
			time.Sleep(20 * time.Millisecond)
			begin := time.Now()
			_, err = store.Update(ctx, staff, id, func(*disputes.Dispute) error { return errNothing })
			if !errors.Is(err, errNothing) {
				check(err)
			}
			same = append(same, time.Since(begin))
			wg.Wait()
		}
		fmt.Println(way.name)
		fmt.Printf("  all thirty rounds are open after       %s\n", spread(all))
		fmt.Printf("  a merchant reads another dispute in    %s\n", spread(reading))
		fmt.Printf("  a change of the same dispute takes     %s\n\n", spread(same))
	}
}

var errNothing = errors.New("nothing to change")

func open() disputes.Dispute {
	d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}, opened)
	check(err)
	return d
}

// won adds a dispute that was won.
func won(ctx context.Context, store *pgstore.Store) disputes.ID {
	d, err := store.Add(ctx, open())
	check(err)
	_, err = store.Update(ctx, staff, d.ID(), func(d *disputes.Dispute) error {
		return errors.Join(d.SendEvidence("courier record", opened), d.Win(opened.AddDate(0, 0, 23)))
	})
	check(err)
	return d.ID()
}

func spread(all []time.Duration) string {
	slices.Sort(all)
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	return fmt.Sprintf("%7.1f ms (%.1f to %.1f)", ms(all[len(all)/2]), ms(all[0]), ms(all[len(all)-1]))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
