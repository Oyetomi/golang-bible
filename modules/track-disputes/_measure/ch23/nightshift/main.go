// Nightshift measures Chapter 23 on real PostgreSQL and embedded NATS JetStream:
//  1. Three planted 3:00 AM faults and what the night-shift metrics show for each (5 runs each):
//     - Fault A: one stuck partition line (notify-p<k>) hidden behind 7 healthy lines
//     - Fault B: card network 503 outage (40 outbound calls, without vs with CircuitBreaker)
//     - Fault C: poison letter in DEAD + refused outbox rows + overdue chase + stale board
//  2. Handler lag while a handler is broken for 2 seconds and during recovery (5 runs)
//  3. Cascading slowness on a 10-connection pool when a slow partner ties up workers vs breaker (5 runs)
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats-server/v2/server"

	"meridian/internal/chase"
	"meridian/internal/inbox"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/ops"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

const runs = 5

func main() {
	ctx := context.Background()
	dbURL, removeDB, err := pgtest.Open(ctx)
	must(err)
	defer func() { _ = removeDB() }()

	pool, err := pgxpool.New(ctx, dbURL)
	must(err)
	defer pool.Close()

	var pgVer string
	must(pool.QueryRow(ctx, `SHOW server_version`).Scan(&pgVer))
	fmt.Printf("postgres: %s\n\n", pgVer)

	must(errors.Join(outbox.Migrate(ctx, pool), inbox.Migrate(ctx, pool), chase.Migrate(ctx, pool)))

	measureFaultA(ctx)
	measureFaultB()
	measureFaultC(ctx, pool)
	measureBrokenHandlerLag(ctx)
	measureCascadePool(ctx, dbURL)
}

func startNATS() (*server.Server, string, func()) {
	dir, err := os.MkdirTemp("", "ch23-nats-*")
	must(err)
	s, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: -1,
		JetStream: true, StoreDir: dir,
		NoLog: true, NoSigs: true,
	})
	must(err)
	s.Start()
	if !s.ReadyForConnections(10 * time.Second) {
		panic("nats server not ready")
	}
	return s, s.ClientURL(), func() {
		s.Shutdown()
		s.WaitForShutdown()
		_ = os.RemoveAll(dir)
	}
}

// Fault A: one stuck partition line among 8 ordered lines while 7 lines process 80 events cleanly.
func measureFaultA(ctx context.Context) {
	fmt.Println("=== Fault 1: One stuck partition line (notify-p<k>) among 8 lines (5 runs) ===")
	stuckLine := fmt.Sprintf("notify-p%d", messaging.PartitionOf("D-17"))
	base := time.Date(2027, time.March, 5, 3, 0, 0, 0, time.UTC)

	var scrapeMS []float64
	var stuckPendingLast int
	var otherMaxAgeSec float64
	var stuckAgeSec float64

	for range runs {
		_, url, stop := startNATS()
		broker, err := messaging.Connect(ctx, url, messaging.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
		must(err)

		release := make(chan struct{})
		var healthyDone atomic.Int32
		must(broker.SubscribeInOrder(ctx, "notify", []string{"event.disputes.dispute_opened"}, func(ctx context.Context, m messaging.Message) error {
			if m.About == "D-17" {
				<-release
				return nil
			}
			healthyDone.Add(1)
			return nil
		}))

		// Publish 1 stuck event on D-17's line (aged 180s), 4 queued behind it on the same line,
		// and 80 healthy events spread across the other 7 lines.
		m0, _ := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: "D-17", MerchantID: "M-4"}, base)
		must(broker.Publish(ctx, m0))
		for i := 1; i <= 4; i++ {
			mi, _ := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: "D-17", MerchantID: "M-4"}, base.Add(time.Duration(i)*10*time.Second))
			must(broker.Publish(ctx, mi))
		}
		healthySent := 0
		for i := 1; healthySent < 80; i++ {
			id := fmt.Sprintf("D-%d", 100+i)
			if messaging.PartitionOf(id) == messaging.PartitionOf("D-17") {
				continue
			}
			ev, _ := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: id, MerchantID: "M-4"}, base.Add(175*time.Second))
			must(broker.Publish(ctx, ev))
			healthySent++
		}

		// Wait until all 80 healthy events on the other 7 lines finish.
		deadline := time.Now().Add(10 * time.Second)
		for healthyDone.Load() < 80 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}

		t0 := time.Now()
		lines, err := broker.Lag(ctx, base.Add(180*time.Second))
		must(err)
		scrapeMS = append(scrapeMS, float64(time.Since(t0).Microseconds())/1000.0)

		otherMaxAgeSec = 0
		for _, l := range lines {
			if l.Line == stuckLine {
				stuckPendingLast = int(l.Pending) + l.AckPending
				stuckAgeSec = l.OldestAge.Seconds()
			} else if l.Listener == "notify" && l.OldestAge.Seconds() > otherMaxAgeSec {
				otherMaxAgeSec = l.OldestAge.Seconds()
			}
		}

		close(release)
		broker.Close()
		stop()
	}

	fmt.Printf("  stuck line: %s  queued+in_hand=%d  oldest_age=%.1fs\n", stuckLine, stuckPendingLast, stuckAgeSec)
	fmt.Printf("  other 7 lines (80 events done): max_oldest_age=%.1fs\n", otherMaxAgeSec)
	fmt.Printf("  broker.Lag inspection time: median %.2f ms (range %.2f–%.2f ms)\n\n", median(scrapeMS), minOf(scrapeMS), maxOf(scrapeMS))
}

// Fault B: card network returning 503 with 40ms per failed attempt, 40 calls arriving concurrently (8 workers).
func measureFaultB() {
	fmt.Println("=== Fault 2: Card network 503 outage — 40 calls across 8 workers (5 runs) ===")
	errDown := errors.New("503 service unavailable")
	const calls = 40
	const callLatency = 40 * time.Millisecond

	var noBreakerMS, withBreakerMS []float64
	var noBreakerHits, withBreakerHits, withBreakerRejected int

	for range runs {
		// Without breaker: every call hits the dead network and waits 40ms.
		var hits1 atomic.Int32
		t0 := time.Now()
		runWorkers(8, calls, func() {
			hits1.Add(1)
			time.Sleep(callLatency)
		})
		noBreakerMS = append(noBreakerMS, float64(time.Since(t0).Microseconds())/1000.0)
		noBreakerHits = int(hits1.Load())

		// With CircuitBreaker (threshold=5, cooldown=30s): first 5 fail and trip open;
		// remaining calls reject immediately in microseconds without waiting on the dead network.
		cb := ops.NewCircuitBreaker(ops.BreakerConfig{
			Threshold:  5,
			Cooldown:   30 * time.Second,
			ShouldTrip: func(err error) bool { return errors.Is(err, errDown) },
		})
		var hits2, rejected atomic.Int32
		t1 := time.Now()
		runWorkers(8, calls, func() {
			err := cb.Do(func() error {
				hits2.Add(1)
				time.Sleep(callLatency)
				return errDown
			})
			if errors.Is(err, ops.ErrBreakerOpen) {
				rejected.Add(1)
			}
		})
		withBreakerMS = append(withBreakerMS, float64(time.Since(t1).Microseconds())/1000.0)
		withBreakerHits = int(hits2.Load())
		withBreakerRejected = int(rejected.Load())
	}

	fmt.Printf("  without breaker: downstream_hits=%d  rejected=0   wall_time median %.1f ms (range %.1f–%.1f ms)\n",
		noBreakerHits, median(noBreakerMS), minOf(noBreakerMS), maxOf(noBreakerMS))
	fmt.Printf("  with breaker(5): downstream_hits=%d  rejected=%d  wall_time median %.1f ms (range %.1f–%.1f ms)\n\n",
		withBreakerHits, withBreakerRejected, median(withBreakerMS), minOf(withBreakerMS), maxOf(withBreakerMS))
}

func runWorkers(workers, total int, fn func()) {
	jobs := make(chan struct{}, total)
	for range total {
		jobs <- struct{}{}
	}
	close(jobs)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range jobs {
				fn()
			}
		})
	}
	wg.Wait()
}

// Fault C: poison letter in DEAD + refused outbox rows + unfinished inbox + overdue chases.
func measureFaultC(ctx context.Context, pool *pgxpool.Pool) {
	fmt.Println("=== Fault 3: Poison letter + refused outbox + unfinished inbox + overdue chase (5 runs) ===")
	base := time.Date(2027, time.March, 5, 3, 0, 0, 0, time.UTC)
	now := base.Add(4 * time.Minute)

	// Plant state in Postgres once and query 5 times to measure snapshot collection latency.
	mustExec(ctx, pool, `TRUNCATE outbox, inbox, chases`)
	for i := range 2 {
		ev, _ := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: fmt.Sprintf("D-%d", 40+i), MerchantID: "M-4"}, base.Add(time.Duration(i)*30*time.Second))
		must(pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			return outbox.Write(ctx, tx, fmt.Sprintf("D-%d", 40+i), ev)
		}))
	}
	mustExec(ctx, pool, `UPDATE outbox SET refused = 5, last_error = 'broker timeout'`)
	mustExec(ctx, pool, `INSERT INTO inbox (listener, message_id, began_at) VALUES ('notify', 'msg-stuck-1', $1)`, base.Add(2*time.Minute))
	keeper := chase.NewKeeper(pool, func(context.Context, pgx.Tx, chase.Chase, chase.Order) error { return nil })
	for i := range 2 {
		c := chase.Start(chase.Round{Dispute: fmt.Sprintf("D-%d", 50+i), Number: 1}, "M-4", base.Add(7*24*time.Hour), base.Add(14*24*time.Hour), base)
		must(keeper.Open(ctx, fmt.Sprintf("open-%d", i), c))
	}
	mustExec(ctx, pool, `UPDATE chases SET wake_at = $1 WHERE dispute = 'D-50'`, base)
	mustExec(ctx, pool, `UPDATE chases SET wake_at = $1 WHERE dispute = 'D-51'`, base.Add(2*time.Minute))

	_, url, stop := startNATS()
	defer stop()
	broker, err := messaging.Connect(ctx, url, messaging.Options{
		RetryAfter: 10 * time.Millisecond,
		Tries:      1,
		Log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	must(err)
	defer broker.Close()

	must(broker.Subscribe(ctx, "notify", []string{"event.disputes.dispute_opened"}, func(ctx context.Context, m messaging.Message) error {
		return messaging.Permanent(errors.New("no mail address for M-9"))
	}))
	poison, _ := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: "D-31", MerchantID: "M-9"}, base)
	must(broker.Publish(ctx, poison))
	for {
		counts, err := broker.DeadCounts(ctx)
		must(err)
		if counts["notify"] == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	var checkMS []float64
	var ob outbox.Status
	var ib inbox.Status
	var ch chase.Status
	var dead map[string]int
	for range runs {
		t0 := time.Now()
		ob, err = outbox.Check(ctx, pool, now)
		must(err)
		ib, err = inbox.Check(ctx, pool, now)
		must(err)
		ch, err = chase.Check(ctx, pool, now)
		must(err)
		dead, err = broker.DeadCounts(ctx)
		must(err)
		checkMS = append(checkMS, float64(time.Since(t0).Microseconds())/1000.0)
	}
	banner := ops.BoardNotice(45*time.Second, 10*time.Second)
	fmt.Printf("  outbox: waiting=%d refused>=5=%d oldest=%.0fs\n", ob.Waiting, ob.RefusedLoud, ob.OldestAge.Seconds())
	fmt.Printf("  inbox:  unfinished=%d oldest=%.0fs\n", ib.Unfinished, ib.OldestAge.Seconds())
	fmt.Printf("  chase:  overdue=%d oldest_overdue=%.0fs stuck=%d\n", ch.Overdue, ch.OldestOverdue.Seconds(), ch.Stuck)
	fmt.Printf("  DEAD:   notify=%d\n", dead["notify"])
	fmt.Printf("  board:  banner=%q\n", banner)
	fmt.Printf("  full night-shift snapshot latency: median %.2f ms (range %.2f–%.2f ms)\n\n", median(checkMS), minOf(checkMS), maxOf(checkMS))
}

// Experiment 2: lag while a handler is broken for 2 seconds under steady 50 events/sec, and after repair.
func measureBrokenHandlerLag(ctx context.Context) {
	fmt.Println("=== Lag while handler is broken (2.0s outage at 50 events/sec) and recovery (5 runs) ===")
	var peakPending []float64
	var peakAgeMS []float64
	var drainMS []float64
	var steadyAgeMS []float64

	for range runs {
		_, url, stop := startNATS()
		broker, err := messaging.Connect(ctx, url, messaging.Options{
			RetryAfter:   100 * time.Millisecond,
			LongestPause: 400 * time.Millisecond,
			Tries:        15,
			Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
		must(err)

		var broken atomic.Bool
		var handled atomic.Int32
		must(broker.Subscribe(ctx, "board-1", []string{"event.disputes.dispute_opened"}, func(ctx context.Context, m messaging.Message) error {
			if broken.Load() {
				return errors.New("temporary downstream failure")
			}
			time.Sleep(2 * time.Millisecond)
			handled.Add(1)
			return nil
		}))

		// Phase 1: 0.5s healthy baseline (25 events at 50/s).
		pubN := func(n int) {
			for i := range n {
				ev, _ := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: fmt.Sprintf("D-%d", i+1), MerchantID: "M-4"}, time.Now().UTC())
				must(broker.Publish(ctx, ev))
				time.Sleep(20 * time.Millisecond)
			}
		}
		pubN(25)
		time.Sleep(60 * time.Millisecond)
		lines, err := broker.Lag(ctx, time.Now().UTC())
		must(err)
		steadyAgeMS = append(steadyAgeMS, lineAgeMS(lines, "board-1"))

		// Phase 2: handler breaks for 2.0 seconds (100 events arrive while broken).
		broken.Store(true)
		pubN(100)
		lines, err = broker.Lag(ctx, time.Now().UTC())
		must(err)
		peakPending = append(peakPending, float64(linePending(lines, "board-1")))
		peakAgeMS = append(peakAgeMS, lineAgeMS(lines, "board-1"))

		// Phase 3: handler repaired -> measure time until all 125 events drain to 0 lag.
		repairStart := time.Now()
		broken.Store(false)
		for handled.Load() < 125 && time.Since(repairStart) < 15*time.Second {
			time.Sleep(15 * time.Millisecond)
		}
		drainMS = append(drainMS, float64(time.Since(repairStart).Microseconds())/1000.0)

		broker.Close()
		stop()
	}

	fmt.Printf("  healthy baseline lag: median %.1f ms (range %.1f–%.1f ms)\n", median(steadyAgeMS), minOf(steadyAgeMS), maxOf(steadyAgeMS))
	fmt.Printf("  end of 2.0s outage:   pending median %.0f (range %.0f–%.0f), oldest age median %.0f ms (range %.0f–%.0f ms)\n",
		median(peakPending), minOf(peakPending), maxOf(peakPending), median(peakAgeMS), minOf(peakAgeMS), maxOf(peakAgeMS))
	fmt.Printf("  recovery drain to 0:  median %.0f ms (range %.0f–%.0f ms)\n\n", median(drainMS), minOf(drainMS), maxOf(drainMS))
}

func lineAgeMS(lines []messaging.LineLag, name string) float64 {
	for _, l := range lines {
		if l.Line == name {
			return float64(l.OldestAge.Microseconds()) / 1000.0
		}
	}
	return 0
}

func linePending(lines []messaging.LineLag, name string) int {
	for _, l := range lines {
		if l.Line == name {
			return int(l.Pending) + l.AckPending
		}
	}
	return 0
}

// Experiment 3: Cascading slowness — slow handler holding a DB connection inside a transaction
// on a 10-connection pool (disputesd MaxConns=10) starves unrelated GET /disputes reads.
func measureCascadePool(ctx context.Context, dbURL string) {
	fmt.Println("=== Cascading slowness: slow partner inside 10-conn DB pool vs circuit breaker (5 runs) ===")
	cfg, err := pgxpool.ParseConfig(dbURL)
	must(err)
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(err)
	defer pool.Close()

	var starvedMS, protectedMS []float64
	errDown := errors.New("503 card network stalled")

	for range runs {
		// Case 1: 10 workers hold a DB tx while waiting 250ms on the hanging partner.
		// An unrelated healthy read ("GET /disputes/D-17") waits behind them for a connection.
		var wg sync.WaitGroup
		started := make(chan struct{}, 10)
		for range 10 {
			wg.Go(func() {
				tx, err := pool.Begin(ctx)
				if err != nil {
					return
				}
				started <- struct{}{}
				time.Sleep(250 * time.Millisecond)
				_ = tx.Rollback(ctx)
			})
		}
		for range 10 {
			<-started
		}
		t0 := time.Now()
		var one int
		must(pool.QueryRow(ctx, `SELECT 1`).Scan(&one))
		starvedMS = append(starvedMS, float64(time.Since(t0).Microseconds())/1000.0)
		wg.Wait()

		// Case 2: Circuit breaker is already open -> workers reject in microseconds without
		// touching the slow partner or holding DB connections.
		cb := ops.NewCircuitBreaker(ops.BreakerConfig{Threshold: 1, Cooldown: time.Minute})
		_ = cb.Do(func() error { return errDown })
		for range 10 {
			wg.Go(func() {
				_ = cb.Do(func() error {
					time.Sleep(250 * time.Millisecond)
					return errDown
				})
			})
		}
		t1 := time.Now()
		must(pool.QueryRow(ctx, `SELECT 1`).Scan(&one))
		protectedMS = append(protectedMS, float64(time.Since(t1).Microseconds())/1000.0)
		wg.Wait()
	}

	fmt.Printf("  unrelated SELECT 1 while 10 workers stall on partner: median %.2f ms (range %.2f–%.2f ms)\n",
		median(starvedMS), minOf(starvedMS), maxOf(starvedMS))
	fmt.Printf("  unrelated SELECT 1 with open circuit breaker:         median %.2f ms (range %.2f–%.2f ms)\n",
		median(protectedMS), minOf(protectedMS), maxOf(protectedMS))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func mustExec(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		panic(err)
	}
}

func median(xs []float64) float64 {
	cp := slices.Clone(xs)
	slices.Sort(cp)
	return cp[len(cp)/2]
}

func minOf(xs []float64) float64 {
	cp := slices.Clone(xs)
	slices.Sort(cp)
	return cp[0]
}

func maxOf(xs []float64) float64 {
	cp := slices.Clone(xs)
	slices.Sort(cp)
	return cp[len(cp)-1]
}
