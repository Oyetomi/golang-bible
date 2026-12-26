// Gap counts disputes without a hold, when programs die with "kill -9" again and again.
//
// Four copies of a small program open disputes as fast as they can, with one PostgreSQL.
// Each copy is killed at a random moment and started again. In the first way the hold is
// booked in the transaction of the dispute, and in the second way right after it.
//
// run.sh puts cmd/disputesd/books.go beside this file, so the hook is the real one.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/ledger"
	"meridian/measure/pgserver"
)

const copies = 4

func main() {
	rounds := flag.Int("rounds", 5, "how many rounds")
	kills := flag.Int("kills", 100, "how many kills for each way in a round")
	flag.Parse()
	if flag.Arg(0) == "open" {
		log.Fatal(open(context.Background(), flag.Arg(1), flag.Arg(2)))
	}
	if err := run(context.Background(), *rounds, *kills); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, rounds, kills int) (err error) {
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	pool, err := server.Pool(ctx, 0)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := ledger.Migrate(ctx, pool); err != nil {
		return err
	}
	fmt.Printf("%d copies of a program that opens disputes. In each round, %d kills for each way.\n\n", copies, kills)
	fmt.Printf("%-20s %5s %9s %7s %8s\n", "the hold is booked", "round", "disputes", "no hold", "orphans")
	ways := []struct{ name, says string }{{"inside", "in one transaction"}, {"after", "in a second one"}}
	missing := map[string][]int{}
	last := 0
	for round := range rounds {
		for _, way := range ways {
			n, without, orphans, err := one(ctx, pool, way.name, kills, &last)
			if err != nil {
				return err
			}
			missing[way.says] = append(missing[way.says], without)
			fmt.Printf("%-20s %5d %9d %7d %8d\n", way.says, round+1, n, without, orphans)
		}
	}
	fmt.Println("\nno hold: disputes that were kept, and their money isn't held")
	fmt.Println("orphans: holds for a dispute that doesn't exist")
	fmt.Println()
	for _, way := range ways {
		m := missing[way.says]
		slices.Sort(m)
		fmt.Printf("%-20s disputes without a hold after %d kills: %d (%d to %d)\n", way.says, kills, m[len(m)/2], m[0], m[len(m)-1])
	}
	return nil
}

// one kills copies that work in one way, and counts what they have left. Last is the
// highest number of a dispute from before.
func one(ctx context.Context, pool *pgxpool.Pool, way string, kills int, last *int) (n, without, orphans int, err error) {
	var wg sync.WaitGroup
	broken := make([]error, copies)
	for i := range copies {
		wg.Go(func() {
			for range kills / copies {
				if err := killOne(way, pool.Config().ConnString()); err != nil {
					broken[i] = err
					return
				}
			}
		})
	}
	wg.Wait()
	if err := errors.Join(broken...); err != nil {
		return 0, 0, 0, err
	}
	time.Sleep(time.Second) // Postgres ends what the dead have left
	err = pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE e.id IS NULL), coalesce(max(substr(d.id, 3)::int), 0),
			(SELECT count(*) FROM ledger_entries l WHERE substr(l.dispute, 3)::int > $1 AND NOT EXISTS (SELECT FROM disputes WHERE id = l.dispute))
		FROM disputes d LEFT JOIN ledger_entries e ON e.dispute = d.id AND e.reason = 'hold'
		WHERE substr(d.id, 3)::int > $1`, *last).Scan(&n, &without, last, &orphans)
	return n, without, orphans, err
}

// killOne starts a copy, and kills it after a moment.
func killOne(way, database string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "open", way, database)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		return fmt.Errorf("a copy ended before it was at work: %w", err)
	}
	time.Sleep(rand.N(100 * time.Millisecond))
	if err := cmd.Process.Kill(); err != nil {
		return err
	}
	_ = cmd.Wait() // it was killed, and that's what Wait says
	return nil
}

// open opens disputes until somebody kills the program.
func open(ctx context.Context, way, database string) error {
	pool, err := pgxpool.New(ctx, database)
	if err != nil {
		return err
	}
	store := pgstore.New(pool)
	if way == "inside" {
		store = pgstore.New(pool, book)
	}
	d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}, time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC))
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		kept, err := store.Add(ctx, d)
		if err != nil {
			return err
		}
		if way == "after" {
			if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return book(ctx, tx, disputes.Dispute{}, kept) }); err != nil {
				return err
			}
		}
		if i == 0 {
			fmt.Println("at work")
		}
	}
}
