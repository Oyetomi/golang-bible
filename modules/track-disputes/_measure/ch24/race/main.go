// Race lets Ana and Ben send evidence for the same dispute at the same moment, many
// times. Once each of them appends in the next free place, and once with the version
// that they decided on.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/money"
	"meridian/internal/sourced"
	"meridian/measure/made"
)

func main() {
	runs := flag.Int("runs", 5, "how many runs of each kind")
	tries := flag.Int("tries", 2000, "how many disputes in each run")
	flag.Parse()
	if err := measure(context.Background(), *runs, *tries); err != nil {
		log.Fatal(err)
	}
}

func measure(ctx context.Context, runs, tries int) error {
	pool, remove, err := made.Database(ctx)
	if err != nil {
		return err
	}
	defer remove()
	fmt.Printf("%d runs of %d disputes; Ana and Ben send evidence for each of them at the same moment\n", runs, tries)
	for _, way := range []struct {
		name   string
		append func(context.Context, *pgxpool.Pool, disputes.ID, int, string) error
	}{
		{"the next free place", nextFreePlace},
		{"the expected version", expectedVersion},
	} {
		var twice, conflicts, refused int
		fmt.Printf("\n%s\n", way.name)
		for run := range runs {
			c, r, err := once(ctx, pool, fmt.Sprintf("%.5s-%d", way.name[4:], run), tries, way.append)
			if err != nil {
				return err
			}
			var doubled int
			if err := pool.QueryRow(ctx, `
				SELECT count(*) FROM (
					SELECT 1 FROM dispute_events WHERE name = 'evidence_sent' AND dispute_id LIKE $1
					GROUP BY dispute_id HAVING count(*) > 1
				) AS d`, fmt.Sprintf("%.5s-%d-%%", way.name[4:], run)).Scan(&doubled); err != nil {
				return err
			}
			fmt.Printf("  run %d: evidence in the list twice %5d, conflicts %5d, told \"already sent\" %5d\n", run+1, doubled, c, r)
			twice, conflicts, refused = twice+doubled, conflicts+c, refused+r
		}
		fmt.Printf("  all:   evidence in the list twice %5d of %d, conflicts %d, told \"already sent\" %d\n", twice, runs*tries, conflicts, refused)
	}
	return nil
}

// once runs one race for each dispute, eight disputes at a time.
func once(ctx context.Context, pool *pgxpool.Pool, name string, tries int, appendOne func(context.Context, *pgxpool.Pool, disputes.ID, int, string) error) (conflicts, refused int, err error) {
	store := sourced.New(pool, func() time.Time { return made.D17 })
	amount, err := money.New(4250, "USD")
	if err != nil {
		return 0, 0, err
	}
	var c, r atomic.Int64
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for w := range errs {
		wg.Go(func() {
			for i := w; i < tries; i += len(errs) {
				id := disputes.ID(fmt.Sprintf("%s-%d", name, i))
				if _, errs[w] = store.Handle(ctx, id, "network", sourced.OpenDispute{Merchant: "M-4", Payment: "P-88", Amount: amount, Reason: "goods_not_received"}); errs[w] != nil {
					return
				}
				var pair sync.WaitGroup
				start, both := make(chan struct{}), make([]error, 2)
				for i, who := range []string{"ana", "ben"} {
					pair.Go(func() {
						<-start
						both[i] = send(ctx, pool, store, id, who, appendOne, &c, &r)
					})
				}
				close(start)
				pair.Wait()
				if errs[w] = errors.Join(both...); errs[w] != nil {
					return
				}
			}
		})
	}
	wg.Wait()
	return int(c.Load()), int(r.Load()), errors.Join(errs...)
}

// send is Handle, taken apart so that conflicts can be counted.
func send(ctx context.Context, pool *pgxpool.Pool, store *sourced.Store, id disputes.ID, who string,
	appendOne func(context.Context, *pgxpool.Pool, disputes.ID, int, string) error, conflicts, refused *atomic.Int64) error {
	for {
		d, err := store.Load(ctx, id)
		if err != nil {
			return err
		}
		_, err = sourced.Decide(d, sourced.SendEvidence{Text: who + "'s file"}, made.D17)
		if errors.Is(err, sourced.ErrAlreadySent) {
			refused.Add(1)
			return nil
		}
		if err != nil {
			return err
		}
		err = appendOne(ctx, pool, id, d.Version, who)
		if errors.Is(err, sourced.ErrConflict) {
			conflicts.Add(1)
			continue
		}
		return err
	}
}

func expectedVersion(ctx context.Context, pool *pgxpool.Pool, id disputes.ID, expected int, who string) error {
	return sourced.New(pool, time.Now).Append(ctx, id, expected, who, sourced.EvidenceSent{Text: who + "'s file"})
}

// nextFreePlace doesn't look at expected. When both writers find the same place free,
// the table refuses one of them, and it tries the next place with the event it has.
func nextFreePlace(ctx context.Context, pool *pgxpool.Pool, id disputes.ID, _ int, who string) error {
	for {
		tag, err := pool.Exec(ctx, `
			INSERT INTO dispute_events (dispute_id, version, name, form, data, who, at)
			SELECT $1, max(version) + 1, 'evidence_sent', 1, jsonb_build_object('text', $2::text), $2, now()
			FROM dispute_events WHERE dispute_id = $1
			ON CONFLICT DO NOTHING`, id, who)
		if err != nil || tag.RowsAffected() == 1 {
			return err
		}
	}
}
