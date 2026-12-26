// Load measures how long it takes to load one dispute: as a row, from its events,
// and from a snapshot.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"slices"
	"time"

	"meridian/internal/sourced"
	"meridian/measure/made"
)

func main() {
	runs := flag.Int("runs", 7, "how many runs of each kind")
	flag.Parse()
	if err := measure(context.Background(), *runs); err != nil {
		log.Fatal(err)
	}
}

func measure(ctx context.Context, runs int) error {
	pool, remove, err := made.Database(ctx)
	if err != nil {
		return err
	}
	defer remove()
	store := sourced.New(pool, func() time.Time { return made.D17 })

	// Around the disputes that we measure there are others, so that no table is empty.
	if _, err := made.Fill(ctx, pool, 5000); err != nil {
		return err
	}

	sizes := []int{10, 100, 1000, 10_000}
	fmt.Printf("%d runs; one run is the median of many loads. The median run, then the fastest and the slowest\n\n", runs)
	fmt.Printf("%7s  %-30s\n", "events", "")
	for _, n := range sizes {
		id := sourced.ID(fmt.Sprintf("long-%d", n))
		events := long(n)
		if err := store.Append(ctx, id, 0, "measure", events...); err != nil {
			return err
		}
		d := sourced.Rebuild(sourced.Dispute{}, events...)
		if _, err := pool.Exec(ctx, `INSERT INTO dispute_rows VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, made.Row(id, made.D17, made.D17, d)...); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, "ANALYZE dispute_events, dispute_rows"); err != nil {
			return err
		}

		loads := max(400/n*10, 30)
		row, err := several(runs, 400, func() error {
			got, err := loadRow(ctx, pool, id)
			if err == nil && got.Version != n {
				err = fmt.Errorf("the row has version %d", got.Version)
			}
			return err
		})
		if err != nil {
			return err
		}
		all, err := several(runs, loads, func() error { // what Load does before step 24-4
			list, err := store.History(ctx, id)
			if err != nil {
				return err
			}
			var got sourced.Dispute
			for _, r := range list {
				got = sourced.Apply(got, r.Event)
			}
			if got != d {
				err = fmt.Errorf("%d events add up to something else", n)
			}
			return err
		})
		if err != nil {
			return err
		}
		apply, err := several(runs, loads, func() error {
			if got := sourced.Rebuild(sourced.Dispute{}, events...); got != d {
				return fmt.Errorf("%d events add up to something else", n)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if _, err := store.Load(ctx, id); err != nil { // leaves a snapshot when the list is long
			return err
		}
		with, err := several(runs, 400, func() error {
			got, err := store.Load(ctx, id)
			if err == nil && got != d {
				err = fmt.Errorf("the snapshot says something else")
			}
			return err
		})
		if err != nil {
			return err
		}
		var kept int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM dispute_snapshots WHERE dispute_id = $1`, id).Scan(&kept); err != nil {
			return err
		}
		label := "Load, starting at a snapshot"
		if kept == 0 {
			label = "Load, too short for a snapshot"
		}
		fmt.Printf("%7d  %-32s %v\n", n, "the row", row)
		fmt.Printf("%7s  %-32s %v\n", "", "all events", all)
		fmt.Printf("%7s  %-32s %v\n", "", "  of that, only Apply", apply)
		fmt.Printf("%7s  %-32s %v\n\n", "", label, with)
	}
	return nil
}

// several returns the median of many, for each run.
func several(runs, many int, f func() error) (made.Times, error) {
	var all made.Times
	for range runs {
		one, err := made.Take(many, f)
		if err != nil {
			return nil, err
		}
		all = append(all, one.Median())
	}
	slices.Sort(all)
	return all, nil
}

// long is a dispute with n events. Real disputes have a handful, so this one gets
// one early credit of a cent after the other.
func long(n int) []sourced.Event {
	money := func(cents int64) sourced.Money {
		m, err := sourced.NewMoney(cents, "USD")
		if err != nil {
			panic(err)
		}
		return m
	}
	events := []sourced.Event{sourced.DisputeOpened{
		Merchant: "M-4", Payment: "P-88", Amount: money(100_000), Reason: "goods_not_received", EvidenceDueAt: made.D17.AddDate(0, 0, 7),
	}}
	for len(events) < n {
		events = append(events, sourced.EarlyCreditGiven{Amount: money(1)})
	}
	return events
}
