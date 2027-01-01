// Worklist seeds 200,000 disputes in a real PostgreSQL instance and compares:
//   - building the worklist through full Dispute aggregates (Restore)
//   - building the worklist through pgstore.ListWorklist (dedicated read model + partial indexes)
//   - deep page 100 with OFFSET vs keyset cursor
//   - partial index size vs full index size
//   - CQRS decorator overhead (Logging + Metrics + Retry)
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

const (
	totalDisputes = 200_000
	openDisputes  = 10_000 // 5% open, 95% closed history
	merchants     = 200    // 1,000 disputes per merchant (50 open, 950 closed)
	runs          = 7
)

func main() {
	log.SetFlags(0)
	ctx := context.Background()
	srv, err := pgserver.New()
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	pool, err := srv.Pool(ctx, 0)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	seedStart := time.Now()
	if err := seed(ctx, pool); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("seeded %d disputes (%d open, %d closed) across %d merchants in %v\n\n",
		totalDisputes, openDisputes, totalDisputes-openDisputes, merchants, time.Since(seedStart).Round(time.Millisecond))

	store := pgstore.New(pool)
	staff := disputes.Caller{Staff: true}
	acme := disputes.Caller{MerchantID: "M-4"}

	// 1. Staff worklist (page 1 of 50 open disputes, sorted by evidence_due_at ASC)
	var aggStaffCount, rmStaffCount int
	aggStaff := bench(func() error {
		items, err := worklistViaAggregates(ctx, pool, "", 50)
		aggStaffCount = len(items)
		return err
	})
	rmStaff := bench(func() error {
		p, err := store.ListWorklist(ctx, disputes.GetWorklistQuery{Caller: staff, Sort: disputes.SortByDue, Limit: 50})
		rmStaffCount = len(p.Items)
		return err
	})

	// 2. Merchant M-4 worklist (page 1 of 50 open disputes, sorted by opened_at DESC)
	var aggM4Count, rmM4Count int
	aggM4 := bench(func() error {
		items, err := worklistViaAggregates(ctx, pool, "M-4", 50)
		aggM4Count = len(items)
		return err
	})
	rmM4 := bench(func() error {
		p, err := store.ListWorklist(ctx, disputes.GetWorklistQuery{Caller: acme, Sort: disputes.SortByOpened, Limit: 50})
		rmM4Count = len(p.Items)
		return err
	})

	// 3. Deep page (page 100, row 5,001..5,050 of the 10,000 open disputes): OFFSET vs keyset cursor.
	cursorAt5000, err := cursorForOffset(ctx, pool, 5000)
	if err != nil {
		log.Fatal(err)
	}
	offsetDeep := bench(func() error {
		_, err := worklistWithOffset(ctx, pool, 5000, 50)
		return err
	})
	cursorDeep := bench(func() error {
		p, err := store.ListWorklist(ctx, disputes.GetWorklistQuery{Caller: staff, Sort: disputes.SortByDue, Limit: 50, Cursor: cursorAt5000})
		if err != nil {
			return err
		}
		if len(p.Items) != 50 {
			return fmt.Errorf("got %d items at cursor 5000", len(p.Items))
		}
		return nil
	})

	fmt.Printf("Staff worklist (200,000 rows, 10,000 open, page of %d/%d):\n", aggStaffCount, rmStaffCount)
	fmt.Printf("  via aggregates (load + Restore): median %7.2f ms (range %.2f–%.2f ms), alloc %.1f MiB\n", aggStaff.medMS, aggStaff.minMS, aggStaff.maxMS, aggStaff.allocMiB)
	fmt.Printf("  via read model (ListWorklist):   median %7.2f ms (range %.2f–%.2f ms), alloc %.3f MiB\n\n", rmStaff.medMS, rmStaff.minMS, rmStaff.maxMS, rmStaff.allocMiB)

	fmt.Printf("Merchant M-4 worklist (1,000 M-4 rows, 50 open, page of %d/%d):\n", aggM4Count, rmM4Count)
	fmt.Printf("  via aggregates (load + Restore): median %7.2f ms (range %.2f–%.2f ms), alloc %.2f MiB\n", aggM4.medMS, aggM4.minMS, aggM4.maxMS, aggM4.allocMiB)
	fmt.Printf("  via read model (ListWorklist):   median %7.2f ms (range %.2f–%.2f ms), alloc %.3f MiB\n\n", rmM4.medMS, rmM4.minMS, rmM4.maxMS, rmM4.allocMiB)

	fmt.Printf("Deep page (page 100, skipping 5,000 open rows):\n")
	fmt.Printf("  OFFSET 5000 LIMIT 50:            median %7.2f ms (range %.2f–%.2f ms)\n", offsetDeep.medMS, offsetDeep.minMS, offsetDeep.maxMS)
	fmt.Printf("  keyset cursor (ListWorklist):    median %7.2f ms (range %.2f–%.2f ms)\n\n", cursorDeep.medMS, cursorDeep.minMS, cursorDeep.maxMS)

	// 4. Query plans & index sizes.
	printPlan(ctx, pool, "EXPLAIN staff open by due", `
		SELECT id, merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, second_opened_at, version
		FROM disputes
		WHERE closed_at IS NULL
		ORDER BY evidence_due_at ASC, id COLLATE "C" ASC
		LIMIT 51`)
	printPlan(ctx, pool, "EXPLAIN merchant M-4 open by opened", `
		SELECT id, merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, second_opened_at, version
		FROM disputes
		WHERE merchant_id = 'M-4' AND closed_at IS NULL
		ORDER BY opened_at DESC, id COLLATE "C" DESC
		LIMIT 51`)

	// Compare partial index size vs full index size.
	if _, err := pool.Exec(ctx, `CREATE INDEX disputes_full_merchant_opened_idx ON disputes (merchant_id, opened_at)`); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Storage sizes:")
	for _, rel := range []string{"disputes", "disputes_worklist_open_idx", "disputes_worklist_due_idx", "disputes_full_merchant_opened_idx"} {
		var pretty string
		var bytes int64
		if err := pool.QueryRow(ctx, `SELECT pg_size_pretty(pg_relation_size($1::regclass)), pg_relation_size($1::regclass)`, rel).Scan(&pretty, &bytes); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("  %-35s %8s (%d bytes)\n", rel, pretty, bytes)
	}

	// 5. CQRS decorator overhead (10,000 Get calls, 5 runs).
	fmt.Println("\nCQRS decorator overhead (10,000 in-memory Get calls, 5 runs):")
	rawNS, decNS := measureDecorators(ctx)
	fmt.Printf("  direct Service.Get:               median %4.0f ns/op (range %.0f–%.0f ns)\n", rawNS.medMS, rawNS.minMS, rawNS.maxMS)
	fmt.Printf("  decorated App.Get (Log+Metrics):  median %4.0f ns/op (range %.0f–%.0f ns)\n", decNS.medMS, decNS.minMS, decNS.maxMS)
}

func seed(ctx context.Context, pool *pgxpool.Pool) error {
	base := time.Date(2026, time.January, 10, 9, 0, 0, 0, time.UTC)
	evidenceBlob := strings.Repeat("courier delivery record signed at 14 Harbour Street, Flat 3; tracking verified. ", 6) // ~480 bytes
	reasons := []string{"goods_not_received", "not_as_described", "duplicate", "processing_error"}

	// Copy disputes in batches of 20,000.
	const batch = 20_000
	var creditRows [][]any
	for start := 1; start <= totalDisputes; start += batch {
		end := min(start+batch-1, totalDisputes)
		rows := make([][]any, 0, end-start+1)
		for i := start; i <= end; i++ {
			id := fmt.Sprintf("D-%d", i)
			merchant := fmt.Sprintf("M-%d", ((i-1)%merchants)+1)
			payment := fmt.Sprintf("P-%d", i)
			reason := reasons[i%len(reasons)]
			opened := base.Add(time.Duration(i) * time.Minute)
			due := opened.AddDate(0, 0, 7)
			isOpen := i > totalDisputes-openDisputes

			var status string
			var ev any
			var closed any
			if isOpen {
				if i%3 == 0 {
					status = "evidence_sent"
					ev = evidenceBlob
				} else {
					status = "needs_evidence"
				}
			} else {
				switch i % 3 {
				case 0:
					status = "won"
					ev = evidenceBlob
				case 1:
					status = "lost"
					ev = evidenceBlob
				default:
					status = "accepted"
				}
				closed = opened.AddDate(0, 0, 14)
			}
			rows = append(rows, []any{
				id, merchant, payment, int64(4250 + (i%50)*100), "USD", reason, status,
				opened, due, ev, int64(1), closed,
			})
			if i%5 == 0 {
				creditRows = append(creditRows, []any{id, fmt.Sprintf("F-%d", i), int64(1000), "USD", opened.Add(time.Hour)})
			}
		}
		_, err := pool.CopyFrom(ctx, pgx.Identifier{"disputes"}, []string{
			"id", "merchant_id", "payment_id", "amount_cents", "currency", "reason", "status",
			"opened_at", "evidence_due_at", "evidence", "version", "closed_at",
		}, pgx.CopyFromRows(rows))
		if err != nil {
			return fmt.Errorf("copy disputes batch %d: %w", start, err)
		}
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"early_credits"}, []string{
		"dispute_id", "id", "amount_cents", "currency", "given_at",
	}, pgx.CopyFromRows(creditRows)); err != nil {
		return fmt.Errorf("copy early_credits: %w", err)
	}
	_, err := pool.Exec(ctx, `ANALYZE disputes; ANALYZE early_credits;`)
	return err
}

// worklistViaAggregates represents the anti-pattern of reusing the write-side entity:
// loading full rows (including evidence blobs and early credits), restoring Dispute
// aggregates, filtering open ones, sorting in Go, and taking the first page.
func worklistViaAggregates(ctx context.Context, pool *pgxpool.Pool, merchant string, limit int) ([]disputes.Dispute, error) {
	sql := `SELECT d.id, d.merchant_id, d.payment_id, d.amount_cents, d.currency, d.reason, d.status,
	               d.opened_at, d.evidence_due_at, COALESCE(d.evidence, ''), d.closed_at, d.version,
	               c.id, c.amount_cents, c.currency, c.given_at
	        FROM disputes d
	        LEFT JOIN early_credits c ON c.dispute_id = d.id`
	var args []any
	if merchant != "" {
		sql += ` WHERE d.merchant_id = $1`
		args = append(args, merchant)
	} else {
		sql += ` WHERE d.closed_at IS NULL`
	}
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := map[disputes.ID]*disputes.Stored{}
	for rows.Next() {
		var (
			id, merch, pay, ccy, reason, status, ev string
			amt, ver                                int64
			openedAt, dueAt                         time.Time
			closedAt                                *time.Time
			cid, cccy                               *string
			camt                                    *int64
			cgiven                                  *time.Time
		)
		if err := rows.Scan(&id, &merch, &pay, &amt, &ccy, &reason, &status, &openedAt, &dueAt, &ev, &closedAt, &ver, &cid, &camt, &cccy, &cgiven); err != nil {
			return nil, err
		}
		did := disputes.ID(id)
		s, ok := byID[did]
		if !ok {
			var cl time.Time
			if closedAt != nil {
				cl = *closedAt
			}
			s = &disputes.Stored{
				ID: did, MerchantID: disputes.MerchantID(merch), PaymentID: disputes.PaymentID(pay),
				AmountMinor: amt, Currency: ccy, Reason: reason, Status: status,
				OpenedAt: openedAt, EvidenceDueAt: dueAt, Evidence: ev, ClosedAt: cl, Version: ver,
			}
			byID[did] = s
		}
		if cid != nil {
			s.EarlyCredits = append(s.EarlyCredits, disputes.StoredCredit{
				ID: disputes.CreditID(*cid), AmountMinor: *camt, Currency: *cccy, GivenAt: *cgiven,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	open := make([]disputes.Dispute, 0, len(byID))
	for _, s := range byID {
		d, err := disputes.Restore(*s)
		if err != nil {
			return nil, err
		}
		if d.ClosedAt().IsZero() {
			open = append(open, d)
		}
	}
	if merchant != "" {
		slices.SortFunc(open, func(a, b disputes.Dispute) int {
			if c := b.OpenedAt().Compare(a.OpenedAt()); c != 0 {
				return c
			}
			return strings.Compare(string(b.ID()), string(a.ID()))
		})
	} else {
		slices.SortFunc(open, func(a, b disputes.Dispute) int {
			if c := a.EvidenceDueAt().Compare(b.EvidenceDueAt()); c != 0 {
				return c
			}
			return strings.Compare(string(a.ID()), string(b.ID()))
		})
	}
	if len(open) > limit {
		open = open[:limit]
	}
	return open, nil
}

func cursorForOffset(ctx context.Context, pool *pgxpool.Pool, offset int) (string, error) {
	var id string
	var due time.Time
	err := pool.QueryRow(ctx, `
		SELECT id, evidence_due_at
		FROM disputes
		WHERE closed_at IS NULL
		ORDER BY evidence_due_at ASC, id COLLATE "C" ASC
		OFFSET $1 LIMIT 1`, offset-1).Scan(&id, &due)
	if err != nil {
		return "", err
	}
	return disputes.EncodeCursor(disputes.SortByDue, due.UTC(), disputes.ID(id)), nil
}

func worklistWithOffset(ctx context.Context, pool *pgxpool.Pool, offset, limit int) (int, error) {
	rows, err := pool.Query(ctx, `
		WITH page AS (
			SELECT d.id, d.merchant_id, d.payment_id, d.amount_cents, d.currency,
			       d.reason, d.status, d.opened_at, d.evidence_due_at,
			       d.second_opened_at, d.version
			FROM disputes d
			WHERE d.closed_at IS NULL
			ORDER BY d.evidence_due_at ASC, d.id COLLATE "C" ASC
			OFFSET $1 LIMIT $2
		)
		SELECT p.id, COALESCE(c.cnt, 0)::int, COALESCE(c.total, 0)::bigint
		FROM page p
		LEFT JOIN LATERAL (
			SELECT count(*) AS cnt, sum(ec.amount_cents) AS total
			FROM early_credits ec WHERE ec.dispute_id = p.id
		) c ON true`, offset, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n, rows.Err()
}

type stats struct {
	medMS, minMS, maxMS float64
	allocMiB            float64
}

func bench(fn func() error) stats {
	// Warmup
	if err := fn(); err != nil {
		log.Fatal(err)
	}
	times := make([]float64, runs)
	var totalAlloc uint64
	for i := range runs {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		if err := fn(); err != nil {
			log.Fatal(err)
		}
		times[i] = float64(time.Since(start).Microseconds()) / 1000.0
		runtime.ReadMemStats(&after)
		totalAlloc += after.TotalAlloc - before.TotalAlloc
	}
	slices.Sort(times)
	return stats{
		medMS:    times[len(times)/2],
		minMS:    times[0],
		maxMS:    times[len(times)-1],
		allocMiB: float64(totalAlloc) / float64(runs) / (1024 * 1024),
	}
}

func printPlan(ctx context.Context, pool *pgxpool.Pool, title, sql string) {
	fmt.Println(title + ":")
	rows, err := pool.Query(ctx, "EXPLAIN "+sql)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var line string
		_ = rows.Scan(&line)
		fmt.Println("  " + line)
	}
	fmt.Println()
}

func measureDecorators(ctx context.Context) (raw, decorated stats) {
	now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	svc := disputes.NewService(memstore.New(), func() time.Time { return now })
	staff := disputes.Caller{Staff: true}
	d, err := svc.Open(ctx, staff, disputes.Details{
		MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received",
	})
	if err != nil {
		log.Fatal(err)
	}
	app := disputes.NewApp(svc, disputes.AppOptions{
		Log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		Observe:    func(string, time.Duration, error) {},
		RetryTries: 3,
	})
	const iters = 10_000
	runN := func(fn func()) stats {
		vals := make([]float64, 5)
		for i := range 5 {
			start := time.Now()
			for range iters {
				fn()
			}
			vals[i] = float64(time.Since(start).Nanoseconds()) / float64(iters)
		}
		slices.Sort(vals)
		return stats{medMS: vals[2], minMS: vals[0], maxMS: vals[4]}
	}
	raw = runN(func() { _, _ = svc.Get(ctx, staff, d.ID()) })
	decorated = runN(func() { _, _ = app.Get.Handle(ctx, disputes.GetDisputeQuery{Caller: staff, ID: d.ID()}) })
	return raw, decorated
}
