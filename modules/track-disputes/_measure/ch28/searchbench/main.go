// Searchbench measures Chapter 28 on 1,000,000 real PostgreSQL disputes:
// 1. ILIKE '%coffee machine%' vs GIN full-text index vs pg_trgm typo fallback
// 2. Page 1 vs Page 5,000 with OFFSET vs keyset cursor
// 3. Rows duplicated on live inserts and skipped on live archives with OFFSET vs keyset cursor
package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
	"meridian/internal/search"
)

const (
	totalRows = 1_000_000
	liveRows  = 250_000
	runs      = 7
	pageSize  = 20
	deepPage  = 5000
)

func main() {
	ctx := context.Background()
	dbURL, remove, err := pgtest.Open(ctx)
	must(err)
	defer func() { _ = remove() }()

	pool, err := pgxpool.New(ctx, dbURL)
	must(err)
	defer pool.Close()

	var pgVer string
	must(pool.QueryRow(ctx, `SHOW server_version`).Scan(&pgVer))
	fmt.Printf("postgres: %s\n", pgVer)

	must(search.Migrate(ctx, pool))

	// Drop indexes during bulk load and recreate them right after with maintenance_work_mem
	// so seeding 1,000,000 rows finishes quickly while producing the exact migrated schema.
	seedStart := time.Now()
	mustExec(ctx, pool, `
		DROP INDEX search_disputes_fts_idx;
		DROP INDEX search_disputes_trgm_idx;
		DROP INDEX search_disputes_live_opened_idx;
		DROP INDEX search_disputes_live_amount_idx;
		DROP INDEX search_disputes_all_live_opened_idx;
		DROP INDEX search_disputes_all_live_amount_idx;
		DROP INDEX search_disputes_live_status_idx;
	`)

	// Seed 1,000,000 disputes: 750,000 archived + 250,000 live across 500 merchants.
	// Place 80 "Coffee machine" summary hits and 80 evidence hits in the older half of the
	// live window (March), including M-4 (g % 500 == 3), so ILIKE cannot exit early on row 1.
	mustExec(ctx, pool, `
		INSERT INTO search_disputes (
			id, merchant_id, payment_id, status, reason, summary, evidence,
			amount_minor, currency, opened_at, archived_at
		)
		SELECT
			'D-' || lpad(g::text, 7, '0'),
			'M-' || ((g % 500) + 1)::text,
			'P-' || g::text,
			CASE WHEN g <= 750000 THEN 'accepted'
			     WHEN g % 3 = 0 THEN 'evidence_sent'
			     ELSE 'needs_evidence' END,
			CASE WHEN g % 4 = 0 THEN 'item_not_as_described' ELSE 'goods_not_received' END,
			CASE
				WHEN g BETWEEN 760000 AND 860000 AND g % 1250 = 3 THEN 'Coffee machine delivery dispute batch ' || (g % 97)::text
				WHEN g BETWEEN 760000 AND 860000 AND g % 2500 = 17 THEN 'Kaffeemaschine Versand paket ' || (g % 53)::text
				WHEN g % 5 = 0 THEN 'Monthly subscription renewal charge ' || (g % 100)::text
				WHEN g % 5 = 1 THEN 'Parcel tracking number missing ' || (g % 100)::text
				WHEN g % 5 = 2 THEN 'Duplicate card charge at terminal ' || (g % 100)::text
				WHEN g % 5 = 3 THEN 'Damaged ceramic cookware shipment ' || (g % 100)::text
				ELSE 'Standard online order inquiry ' || (g % 100)::text
			END,
			CASE
				WHEN g BETWEEN 760000 AND 860000 AND g % 1250 = 503 THEN 'Courier left note regarding the coffee machine box at reception'
				ELSE 'Courier delivery receipt ref ' || g::text
			END,
			1000 + ((g * 37) % 95000),
			'USD',
			timestamptz '2026-01-01 00:00:00Z' + (g * interval '30 seconds'),
			CASE WHEN g <= 750000 THEN timestamptz '2026-06-01 00:00:00Z' + (g * interval '10 seconds') ELSE NULL END
		FROM generate_series(1, $1) AS g`, totalRows)

	loadDur := time.Since(seedStart)

	idxStart := time.Now()
	mustExec(ctx, pool, `SET maintenance_work_mem = '512MB'`)
	mustExec(ctx, pool, `CREATE INDEX search_disputes_fts_idx ON search_disputes USING GIN (search_vec)`)
	ftsBuild := time.Since(idxStart)

	trgmStart := time.Now()
	mustExec(ctx, pool, `CREATE INDEX search_disputes_trgm_idx ON search_disputes USING GIN (trgm_text public.gin_trgm_ops)`)
	trgmBuild := time.Since(trgmStart)

	btreeStart := time.Now()
	mustExec(ctx, pool, `
		CREATE INDEX search_disputes_live_opened_idx ON search_disputes (merchant_id, opened_at DESC, id COLLATE "C" DESC) WHERE archived_at IS NULL;
		CREATE INDEX search_disputes_live_amount_idx ON search_disputes (merchant_id, amount_minor DESC, id COLLATE "C" DESC) WHERE archived_at IS NULL;
		CREATE INDEX search_disputes_all_live_opened_idx ON search_disputes (opened_at DESC, id COLLATE "C" DESC) WHERE archived_at IS NULL;
		CREATE INDEX search_disputes_all_live_amount_idx ON search_disputes (amount_minor DESC, id COLLATE "C" DESC) WHERE archived_at IS NULL;
		CREATE INDEX search_disputes_live_status_idx ON search_disputes (merchant_id, status) WHERE archived_at IS NULL;
	`)
	btreeBuild := time.Since(btreeStart)
	mustExec(ctx, pool, `ANALYZE search_disputes`)

	fmt.Printf("Seeded %d disputes (%d live, %d archived) in %.2fs\n", totalRows, liveRows, totalRows-liveRows, loadDur.Seconds())
	fmt.Printf("Index build times: GIN FTS %.2fs, GIN pg_trgm %.2fs, 5 partial B-trees %.2fs\n\n",
		ftsBuild.Seconds(), trgmBuild.Seconds(), btreeBuild.Seconds())

	// Report disk sizes.
	fmt.Println("=== Sizes on disk (1,000,000 rows, 250,000 live) ===")
	for _, rel := range []string{
		"search_disputes",
		"search_disputes_fts_idx",
		"search_disputes_trgm_idx",
		"search_disputes_all_live_opened_idx",
		"search_disputes_live_opened_idx",
	} {
		var sz string
		must(pool.QueryRow(ctx, `SELECT pg_size_pretty(pg_relation_size($1::regclass))`, rel).Scan(&sz))
		fmt.Printf("  %-36s %s\n", rel, sz)
	}
	fmt.Println()

	store := search.New(pool)
	staff := search.Caller{Staff: true}
	acme := search.Caller{MerchantID: "M-4"}

	// 1. Search comparison: LIKE vs GIN full-text vs pg_trgm typo fallback
	fmt.Printf("=== 1. Word search on %d disputes (%d runs, median & range) ===\n", totalRows, runs)

	// Warm caches once before timing.
	_, _ = runLikeStaff(ctx, pool, "coffee machine")
	_, _ = runLikeAllRows(ctx, pool, "coffee machine")
	_, _ = store.SearchWords(ctx, staff, "coffee machine", pageSize)
	_, _ = store.SearchWords(ctx, acme, "coffee machine", pageSize)
	_, _ = store.SearchWords(ctx, staff, "cofee mashine", pageSize)

	likeAllTimes, likeAllN := bench(runs, func() int {
		n, err := runLikeAllRows(ctx, pool, "coffee machine")
		must(err)
		return n
	})
	likeStaffTimes, likeStaffN := bench(runs, func() int {
		n, err := runLikeStaff(ctx, pool, "coffee machine")
		must(err)
		return n
	})
	ftsStaffTimes, ftsStaffN := bench(runs, func() int {
		hits, err := store.SearchWords(ctx, staff, "coffee machine", pageSize)
		must(err)
		return len(hits)
	})
	ftsAcmeTimes, ftsAcmeN := bench(runs, func() int {
		hits, err := store.SearchWords(ctx, acme, "coffee machine", pageSize)
		must(err)
		return len(hits)
	})
	trgmStaffTimes, trgmStaffN := bench(runs, func() int {
		hits, err := store.SearchWords(ctx, staff, "cofee mashine", pageSize)
		must(err)
		return len(hits)
	})
	fmt.Printf("  ILIKE '%%coffee machine%%' (all 1M):   %s  (hits=%d)\n", fmtStats(likeAllTimes), likeAllN)
	fmt.Printf("  ILIKE '%%coffee machine%%' (250k live):%s  (hits=%d)\n", fmtStats(likeStaffTimes), likeStaffN)
	fmt.Printf("  GIN full-text (staff):               %s  (hits=%d)\n", fmtStats(ftsStaffTimes), ftsStaffN)
	fmt.Printf("  GIN full-text (merchant M-4):        %s  (hits=%d)\n", fmtStats(ftsAcmeTimes), ftsAcmeN)
	fmt.Printf("  GIN pg_trgm typo 'cofee mashine':    %s  (hits=%d)\n", fmtStats(trgmStaffTimes), trgmStaffN)
	fmt.Println()

	// 2. Pagination: Page 1 vs Page 5,000 (OFFSET vs keyset cursor)
	fmt.Printf("=== 2. Pagination on %d live disputes (%d/page, %d runs) ===\n", liveRows, pageSize, runs)

	// Find exact cursor just before page 5,000 (row 99,980 of live opened_desc).
	var anchorID string
	var anchorAt time.Time
	must(pool.QueryRow(ctx, `
		SELECT id, opened_at
		FROM search_disputes_live
		ORDER BY opened_at DESC, id COLLATE "C" DESC
		LIMIT 1 OFFSET $1`, (deepPage-1)*pageSize-1).Scan(&anchorID, &anchorAt))
	deepCursor := search.EncodeCursor(search.Cursor{Sort: search.SortNewest, OpenedAt: anchorAt, ID: anchorID})

	// Warm.
	_, _ = runOffsetPage(ctx, pool, 0)
	_, _ = runOffsetPage(ctx, pool, (deepPage-1)*pageSize)
	_, _ = store.Find(ctx, staff, search.Query{Sort: search.SortNewest, Limit: pageSize})
	_, _ = store.Find(ctx, staff, search.Query{Sort: search.SortNewest, Limit: pageSize, Cursor: deepCursor})

	off1, _ := bench(runs, func() int { n, err := runOffsetPage(ctx, pool, 0); must(err); return n })
	cur1, _ := bench(runs, func() int {
		p, err := store.Find(ctx, staff, search.Query{Sort: search.SortNewest, Limit: pageSize})
		must(err)
		return len(p.Items)
	})
	off5k, _ := bench(runs, func() int { n, err := runOffsetPage(ctx, pool, (deepPage-1)*pageSize); must(err); return n })
	cur5k, _ := bench(runs, func() int {
		p, err := store.Find(ctx, staff, search.Query{Sort: search.SortNewest, Limit: pageSize, Cursor: deepCursor})
		must(err)
		return len(p.Items)
	})

	fmt.Printf("  Page 1    OFFSET 0:                  %s\n", fmtStats(off1))
	fmt.Printf("  Page 1    keyset cursor:             %s\n", fmtStats(cur1))
	fmt.Printf("  Page 5000 OFFSET 99,980:             %s\n", fmtStats(off5k))
	fmt.Printf("  Page 5000 keyset cursor:             %s\n", fmtStats(cur5k))
	fmt.Println()

	// 3. Paging drift while rows are inserted / archived (10 pages x 20 rows = 200 rows)
	fmt.Println("=== 3. Paging drift across 10 pages (20 rows/page, 3 changes between each page) ===")
	offInsDups, curInsDups := measureInsertDrift(ctx, pool, store)
	offArchSkips, curArchSkips := measureArchiveDrift(ctx, pool, store)
	fmt.Printf("  Live inserts at top (3/page):   OFFSET duplicates = %d,  keyset duplicates = %d\n", offInsDups, curInsDups)
	fmt.Printf("  Live archives above (3/page):   OFFSET skipped    = %d,  keyset skipped    = %d\n", offArchSkips, curArchSkips)
}

func runLikeAllRows(ctx context.Context, pool *pgxpool.Pool, q string) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT id FROM search_disputes
		WHERE summary ILIKE '%' || $1 || '%' OR evidence ILIKE '%' || $1 || '%'
		ORDER BY opened_at DESC, id COLLATE "C" DESC
		LIMIT $2`, q, pageSize)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		n++
	}
	return n, rows.Err()
}

func runLikeStaff(ctx context.Context, pool *pgxpool.Pool, q string) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT id FROM search_disputes_live
		WHERE summary ILIKE '%' || $1 || '%' OR evidence ILIKE '%' || $1 || '%'
		ORDER BY opened_at DESC, id COLLATE "C" DESC
		LIMIT $2`, q, pageSize)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		n++
	}
	return n, rows.Err()
}

func runOffsetPage(ctx context.Context, pool *pgxpool.Pool, offset int) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT id FROM search_disputes_live
		ORDER BY opened_at DESC, id COLLATE "C" DESC
		LIMIT $1 OFFSET $2`, pageSize, offset)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		n++
	}
	return n, rows.Err()
}

func measureInsertDrift(ctx context.Context, pool *pgxpool.Pool, store *search.Store) (offDups, curDups int) {
	// Isolated merchant M-DRIFT-INS with 200 disputes.
	const merchant = "M-DRIFT-INS"
	base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	for i := 1; i <= 200; i++ {
		must(store.Upsert(ctx, search.Document{
			ID: fmt.Sprintf("DI-%04d", i), MerchantID: merchant, PaymentID: fmt.Sprintf("PI-%d", i),
			Status: "needs_evidence", Reason: "goods_not_received", Summary: "Drift test",
			AmountMinor: 4250, Currency: "USD", OpenedAt: base.Add(time.Duration(i) * time.Minute),
		}))
	}
	caller := search.Caller{MerchantID: merchant}

	// Walk 10 pages with OFFSET while inserting 3 new rows at the top after each page.
	seenOff := map[string]bool{}
	nextInsert := 1
	for p := range 10 {
		rows, err := pool.Query(ctx, `
			SELECT id FROM search_disputes_live
			WHERE merchant_id = $1
			ORDER BY opened_at DESC, id COLLATE "C" DESC
			LIMIT $2 OFFSET $3`, merchant, pageSize, p*pageSize)
		must(err)
		for rows.Next() {
			var id string
			must(rows.Scan(&id))
			if seenOff[id] {
				offDups++
			}
			seenOff[id] = true
		}
		rows.Close()
		if p < 9 {
			for range 3 {
				must(store.Upsert(ctx, search.Document{
					ID: fmt.Sprintf("DI-NEW-%03d", nextInsert), MerchantID: merchant, PaymentID: "PI-N",
					Status: "needs_evidence", Reason: "goods_not_received", Summary: "New",
					AmountMinor: 4250, Currency: "USD", OpenedAt: base.Add(time.Duration(500+nextInsert) * time.Minute),
				}))
				nextInsert++
			}
		}
	}

	// Clean new inserts and repeat exact same 10-page walk with keyset cursor.
	mustExec(ctx, pool, `DELETE FROM search_disputes WHERE id LIKE 'DI-NEW-%'`)
	seenCur := map[string]bool{}
	cur := ""
	nextInsert = 1
	for p := range 10 {
		page, err := store.Find(ctx, caller, search.Query{Sort: search.SortNewest, Limit: pageSize, Cursor: cur})
		must(err)
		for _, d := range page.Items {
			if seenCur[d.ID] {
				curDups++
			}
			seenCur[d.ID] = true
		}
		cur = page.NextCursor
		if p < 9 {
			for range 3 {
				must(store.Upsert(ctx, search.Document{
					ID: fmt.Sprintf("DI-NEW-%03d", nextInsert), MerchantID: merchant, PaymentID: "PI-N",
					Status: "needs_evidence", Reason: "goods_not_received", Summary: "New",
					AmountMinor: 4250, Currency: "USD", OpenedAt: base.Add(time.Duration(500+nextInsert) * time.Minute),
				}))
				nextInsert++
			}
		}
	}
	return offDups, curDups
}

func measureArchiveDrift(ctx context.Context, pool *pgxpool.Pool, store *search.Store) (offSkips, curSkips int) {
	const merchant = "M-DRIFT-ARCH"
	base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	reset := func() {
		mustExec(ctx, pool, `DELETE FROM search_disputes WHERE merchant_id = $1`, merchant)
		for i := 1; i <= 200; i++ {
			must(store.Upsert(ctx, search.Document{
				ID: fmt.Sprintf("DA-%04d", i), MerchantID: merchant, PaymentID: fmt.Sprintf("PA-%d", i),
				Status: "needs_evidence", Reason: "goods_not_received", Summary: "Archive drift",
				AmountMinor: 4250, Currency: "USD", OpenedAt: base.Add(time.Duration(i) * time.Minute),
			}))
		}
	}
	caller := search.Caller{MerchantID: merchant}
	archived := map[string]bool{}

	// OFFSET walk: archive 3 already-seen rows from page 1 after each page.
	reset()
	seenOff := map[string]bool{}
	var page1IDs []string
	archIdx := 0
	for p := range 10 {
		rows, err := pool.Query(ctx, `
			SELECT id FROM search_disputes_live
			WHERE merchant_id = $1
			ORDER BY opened_at DESC, id COLLATE "C" DESC
			LIMIT $2 OFFSET $3`, merchant, pageSize, p*pageSize)
		must(err)
		for rows.Next() {
			var id string
			must(rows.Scan(&id))
			seenOff[id] = true
			page1IDs = append(page1IDs, id)
		}
		rows.Close()
		if p < 9 {
			for range 3 {
				if archIdx < len(page1IDs) {
					id := page1IDs[archIdx]
					archIdx++
					archived[id] = true
					must(store.Archive(ctx, caller, id, base.Add(24*time.Hour)))
				}
			}
		}
	}
	// Count live rows (never archived) that OFFSET skipped.
	for i := 1; i <= 200; i++ {
		id := fmt.Sprintf("DA-%04d", i)
		if !archived[id] && !seenOff[id] {
			offSkips++
		}
	}

	// Keyset cursor walk with the exact same archives of already-seen rows.
	reset()
	seenCur := map[string]bool{}
	archivedCur := map[string]bool{}
	var seenOrder []string
	archIdx = 0
	cur := ""
	for {
		page, err := store.Find(ctx, caller, search.Query{Sort: search.SortNewest, Limit: pageSize, Cursor: cur})
		must(err)
		for _, d := range page.Items {
			seenCur[d.ID] = true
			seenOrder = append(seenOrder, d.ID)
		}
		if page.NextCursor == "" {
			break
		}
		cur = page.NextCursor
		for range 3 {
			if archIdx < len(seenOrder) {
				id := seenOrder[archIdx]
				archIdx++
				archivedCur[id] = true
				must(store.Archive(ctx, caller, id, base.Add(24*time.Hour)))
			}
		}
	}
	for i := 1; i <= 200; i++ {
		id := fmt.Sprintf("DA-%04d", i)
		if !archivedCur[id] && !seenCur[id] {
			curSkips++
		}
	}
	return offSkips, curSkips
}

func bench(n int, fn func() int) ([]time.Duration, int) {
	times := make([]time.Duration, 0, n)
	last := 0
	for range n {
		t0 := time.Now()
		last = fn()
		times = append(times, time.Since(t0))
	}
	slices.Sort(times)
	return times, last
}

func fmtStats(times []time.Duration) string {
	med := times[len(times)/2]
	lo, hi := times[0], times[len(times)-1]
	return fmt.Sprintf("median %7.2f ms (range %.2f–%.2f ms)",
		float64(med)/float64(time.Millisecond),
		float64(lo)/float64(time.Millisecond),
		float64(hi)/float64(time.Millisecond))
}

func mustExec(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		log.Fatalf("exec %q: %v", sql, err)
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
