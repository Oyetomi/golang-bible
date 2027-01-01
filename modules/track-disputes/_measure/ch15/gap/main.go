// Gap measures 1,000 SIGKILL kills of processes that open real disputes in
// PostgreSQL and then publish DisputeOpened to NATS JetStream — the exact gap
// between "save" and "publish" that chapter 15 leaves open and chapter 17 closes.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const copies = 4

var (
	check  = brokerd.Check
	in2027 = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
)

func main() {
	brokerd.Main()
	kills := flag.Int("kills", 1000, "how many kills in total")
	flag.Parse()
	if flag.Arg(0) == "worker" {
		worker(flag.Arg(1), flag.Arg(2))
		return
	}

	pg, err := pgserver.New("max_connections=400")
	check(err)
	defer pg.Close()

	dbURL, err := pg.Database("gap")
	check(err)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	check(err)
	defer pool.Close()
	check(pgstore.Migrate(ctx, pool))

	dir, err := os.MkdirTemp("", "ch15-gap-")
	check(err)
	defer os.RemoveAll(dir)
	brk := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer brk.Kill()

	// Ensure EVENTS stream exists before workers start.
	initBroker, err := messaging.Connect(ctx, brk.URL, messaging.Options{})
	check(err)
	initBroker.Close()

	var wg sync.WaitGroup
	perCopy := *kills / copies
	for range copies {
		wg.Go(func() {
			for range perCopy {
				cmd, stop := startWorker(dbURL, brk.URL)
				time.Sleep(5*time.Millisecond + rand.N(45*time.Millisecond))
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				stop()
			}
		})
	}
	wg.Wait()

	// Compare all saved disputes in PostgreSQL against all DisputeOpened events in NATS.
	published := readPublishedIDs(ctx, brk.URL)
	rows, err := pool.Query(ctx, `SELECT id FROM disputes`)
	check(err)
	defer rows.Close()
	var kept, lost int
	for rows.Next() {
		var id string
		check(rows.Scan(&id))
		kept++
		if !published[id] {
			lost++
		}
	}
	check(rows.Err())

	fmt.Printf("Save-then-publish under %d kills (%d parallel workers, PostgreSQL + NATS JetStream):\n", *kills, copies)
	fmt.Printf("  disputes saved in PostgreSQL:       %6d\n", kept)
	fmt.Printf("  DisputeOpened events in broker:     %6d\n", len(published))
	fmt.Printf("  saved disputes with NO event (lost): %5d\n", lost)
}

func startWorker(dbURL, natsURL string) (*exec.Cmd, func()) {
	self, err := os.Executable()
	check(err)
	cmd := exec.Command(self, "worker", dbURL, natsURL)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())
	_, _ = bufio.NewReader(out).ReadString('\n')
	return cmd, func() { _ = out.Close() }
}

func worker(dbURL, natsURL string) {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dbURL)
	check(err)
	cfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer pool.Close()

	brk, err := messaging.Connect(ctx, natsURL, messaging.Options{})
	check(err)
	defer brk.Close()

	store := pgstore.New(pool)
	svc := disputes.NewService(store, func() time.Time { return in2027 })
	staff := disputes.Caller{Staff: true}

	fmt.Println("ready")
	for i := 0; ; i++ {
		d, err := svc.Open(ctx, staff, disputes.Details{
			MerchantID:  "M-4",
			PaymentID:   disputes.PaymentID(fmt.Sprintf("P-%d", i)),
			AmountMinor: 4250,
			Currency:    "USD",
			Reason:      "goods_not_received",
		})
		if err != nil {
			continue
		}
		// This is the gap: the dispute is committed in PostgreSQL, and we have not published yet.
		m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
			DisputeID:     string(d.ID()),
			MerchantID:    string(d.MerchantID()),
			PaymentID:     string(d.PaymentID()),
			AmountCents:   d.Amount().Minor(),
			Currency:      d.Amount().Currency(),
			Reason:        d.Reason(),
			EvidenceDueAt: d.EvidenceDueAt(),
		}, d.OpenedAt())
		if err != nil {
			continue
		}
		_ = brk.Publish(ctx, m)
	}
}

func readPublishedIDs(ctx context.Context, url string) map[string]bool {
	nc, err := nats.Connect(url)
	check(err)
	defer nc.Close()
	js, err := jetstream.New(nc)
	check(err)
	s, err := js.Stream(ctx, "EVENTS")
	check(err)
	info, err := s.Info(ctx)
	check(err)
	c, err := s.OrderedConsumer(ctx, jetstream.OrderedConsumerConfig{})
	check(err)
	iter, err := c.Messages()
	check(err)
	defer iter.Stop()

	seen := map[string]bool{}
	for range info.State.Msgs {
		msg, err := iter.Next()
		check(err)
		var ev contracts.DisputeOpened
		_ = messaging.HandleEvent(func(_ context.Context, e contracts.DisputeOpened) error {
			ev = e
			return nil
		})(ctx, messaging.Message{Subject: msg.Subject(), Data: msg.Data()})
		if ev.DisputeID != "" {
			seen[ev.DisputeID] = true
		}
	}
	return seen
}
