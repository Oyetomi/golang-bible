// Killed counts news that is lost and news that is handled twice, when programs die
// with "kill -9" again and again.
//
// Four copies of one small program run at the same time, with one PostgreSQL and one
// broker. Each copy opens a dispute about every two milliseconds: it writes a row into
// the table opened and sees to it that the news leaves. Each copy also has a listener
// that adds a row to the table booked for every message, as a ledger adds an amount.
// Each copy is killed at a random moment and started again. At the end, the program
// compares the two tables.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/inbox"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const copies = 4

var check = brokerd.Check

var ways = []struct{ name, says string }{
	{"save-first", "saved, then published"},
	{"publish-first", "published, then saved"},
	{"outbox", "with an outbox"},
	{"both", "with an outbox and an inbox"},
}

func main() {
	brokerd.Main()
	kills := flag.Int("kills", 1000, "how many kills for each way")
	flag.Parse()
	if flag.Arg(0) == "run-the-program" {
		program(flag.Arg(1), flag.Arg(2), flag.Arg(3), flag.Arg(4))
		return
	}
	// PostgreSQL needs a moment to notice that a client was killed, so there have to be
	// more connections than the living ones need.
	server, err := pgserver.New("max_connections=400")
	check(err)
	defer server.Close()
	fmt.Printf("%d copies of the program, %d kills for each way\n\n", copies, *kills)
	fmt.Printf("%-28s %8s %6s %7s %7s %7s %7s\n", "", "kept", "lost", "untrue", "twice", "resent", "stream")
	for _, way := range ways {
		measure(server, way.name, way.says, *kills)
	}
	fmt.Println()
	fmt.Println("kept:   disputes that were saved")
	fmt.Println("lost:   disputes that were saved, and the listener never heard of them")
	fmt.Println("untrue: disputes that the listener booked, and they were never saved")
	fmt.Println("twice:  disputes that the listener booked more than once")
	fmt.Println("resent: messages that got more than one receipt from the broker")
	fmt.Println("stream: messages that the broker keeps")
}

func measure(server *pgserver.Server, way, says string, kills int) {
	database, err := server.Database("way_" + strings.ReplaceAll(way, "-", "_"))
	check(err)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	check(outbox.Migrate(ctx, pool))
	check(inbox.Migrate(ctx, pool))
	_, err = pool.Exec(ctx, `CREATE TABLE opened (id text NOT NULL); CREATE TABLE booked (id text NOT NULL)`)
	check(err)
	dir, err := os.MkdirTemp("", "ch17-")
	check(err)
	defer os.RemoveAll(dir)
	broker := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer broker.Kill()
	receipts := filepath.Join(dir, "receipts")

	var wg sync.WaitGroup
	for range copies {
		wg.Go(func() {
			for range kills / copies {
				cmd, stop := start(way, database, broker.URL, receipts)
				time.Sleep(rand.N(200 * time.Millisecond))
				check(cmd.Process.Kill())
				_ = cmd.Wait()
				stop()
			}
		})
	}
	wg.Wait()

	// One copy that opens nothing finishes what is left.
	cmd, stop := start(way+"-finish", database, broker.URL, receipts)
	stream := finish(ctx, pool, broker.URL)
	check(cmd.Process.Kill())
	_ = cmd.Wait()
	stop()

	var kept, lost, untrue, twice int
	check(pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM opened),
			(SELECT count(*) FROM opened WHERE id NOT IN (SELECT id FROM booked)),
			(SELECT count(DISTINCT id) FROM booked WHERE id NOT IN (SELECT id FROM opened)),
			(SELECT count(*) FROM (SELECT FROM booked GROUP BY id HAVING count(*) > 1) AS t)`).Scan(&kept, &lost, &untrue, &twice))
	fmt.Printf("%-28s %8d %6d %7d %7d %7d %7d\n", says, kept, lost, untrue, twice, resent(receipts), stream)
}

// start starts one copy, and returns when it's at work.
func start(args ...string) (*exec.Cmd, func()) {
	self, err := os.Executable()
	check(err)
	cmd := exec.Command(self, append([]string{"run-the-program"}, args...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())
	_, err = bufio.NewReader(out).ReadString('\n')
	check(err)
	return cmd, func() { _ = out.Close() }
}

// finish waits until nothing is on its way any more, and returns how many messages the
// broker keeps.
func finish(ctx context.Context, pool *pgxpool.Pool, url string) uint64 {
	nc, err := nats.Connect(url)
	check(err)
	defer nc.Close()
	js, err := jetstream.New(nc)
	check(err)
	c, err := js.Consumer(ctx, "EVENTS", "ledger")
	check(err)
	for {
		var waiting int
		check(pool.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE sent_at IS NULL`).Scan(&waiting))
		info, err := c.Info(ctx)
		check(err)
		if waiting == 0 && info.NumPending == 0 && info.NumAckPending == 0 {
			stream, err := js.Stream(ctx, "EVENTS")
			check(err)
			return stream.CachedInfo().State.Msgs
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func resent(receipts string) (twice int) {
	text, err := os.ReadFile(receipts)
	check(err)
	seen := map[string]int{}
	for _, id := range strings.Fields(string(text)) {
		if seen[id]++; seen[id] == 2 {
			twice++
		}
	}
	return twice
}

// noting is a publisher that writes the id of each message with a receipt into a file.
type noting struct {
	*messaging.Broker
	file *os.File
}

func (n noting) Publish(ctx context.Context, m messaging.Message) error {
	if err := n.Broker.Publish(ctx, m); err != nil {
		return err
	}
	_, err := fmt.Fprintln(n.file, m.ID)
	return err
}

// program is what dies.
func program(way, database, url, receipts string) {
	way, finishing := strings.CutSuffix(way, "-finish")
	ctx := context.Background()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool, err := pgxpool.New(ctx, database)
	check(err)
	broker, err := messaging.Connect(ctx, url, messaging.Options{AckWait: 500 * time.Millisecond, RetryAfter: 10 * time.Millisecond, Log: quiet})
	check(err)
	file, err := os.OpenFile(receipts, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	check(err)
	publisher := noting{broker, file}

	book := func(ctx context.Context, m messaging.Message) error {
		_, err := pool.Exec(ctx, `INSERT INTO booked VALUES ($1)`, m.ID)
		return err
	}
	if way == "both" {
		book = func(ctx context.Context, m messaging.Message) error {
			return inbox.Once(ctx, pool, "ledger", m.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO booked VALUES ($1)`, m.ID)
				return err
			})
		}
	}
	check(broker.Subscribe(ctx, "ledger", []string{messaging.EventSubject(contracts.DisputeOpened{})}, book))
	if way == "outbox" || way == "both" {
		go outbox.NewForwarder(pool, publisher, outbox.Options{Log: quiet}).Run(ctx)
	}
	fmt.Println("at work")
	if finishing {
		select {}
	}
	for {
		m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
			DisputeID: "D-17", MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		}, time.Now())
		check(err)
		check(open(ctx, way, pool, publisher, m))
		time.Sleep(rand.N(4 * time.Millisecond))
	}
}

// open saves a dispute and sees to it that the news leaves.
func open(ctx context.Context, way string, pool *pgxpool.Pool, to messaging.Publisher, m messaging.Message) error {
	const save = `INSERT INTO opened VALUES ($1)`
	switch way {
	case "save-first":
		if _, err := pool.Exec(ctx, save, m.ID); err != nil {
			return err
		}
		return to.Publish(ctx, m)
	case "publish-first":
		if err := to.Publish(ctx, m); err != nil {
			return err
		}
		_, err := pool.Exec(ctx, save, m.ID)
		return err
	default:
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, save, m.ID); err != nil {
				return err
			}
			return outbox.Write(ctx, tx, m.ID, m) // each about something else, so all can leave
		})
	}
}
