package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/board"
	"meridian/internal/messaging"
	"meridian/internal/ops"
)

// defaultBoardLagWarn is how far behind the shown staff board may be before GET /board
// adds the warning banner promised in chapter 20.
const defaultBoardLagWarn = 10 * time.Second

// nightShift joins every subsystem's health reading into one ops.Metrics registry,
// serves GET /metrics and POST /ops/slowdown, and supplies the lag banner on GET /board.
type nightShift struct {
	metrics   *ops.Metrics
	pool      *pgxpool.Pool
	broker    *messaging.Broker
	overview  *staffBoard
	keeps     *archivist
	breaker   *ops.CircuitBreaker
	slowdown  *ops.Slowdown
	now       func() time.Time
	log       *slog.Logger
	warnAfter time.Duration
}

// collectSnapshot reads every subsystem that answers the four night-shift questions.
//
// TODO: collect outbox.Check, inbox.Check, chase.Check, broker.Lag (including shown
// board lag), broker.DeadCounts, archive missing lines and free bytes, breaker state,
// and slowdown delay.
func (n *nightShift) collectSnapshot(ctx context.Context) ops.Snapshot {
	return ops.Snapshot{}
}

// refresh reads all subsystems once and publishes the resulting gauges.
func (n *nightShift) refresh(ctx context.Context) ops.Snapshot {
	snap := n.collectSnapshot(ctx)
	n.metrics.Apply(snap)
	return snap
}

// poll refreshes gauges periodically until ctx ends.
func (n *nightShift) poll(ctx context.Context, every time.Duration) {
	every = cmp.Or(every, 5*time.Second)
	n.refresh(ctx)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n.refresh(ctx)
		}
	}
}

// serveMetrics refreshes gauges with a short timeout and writes Prometheus text output.
func (n *nightShift) serveMetrics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	n.refresh(ctx)
	n.metrics.Handler().ServeHTTP(w, r)
}

// boardNoticeHeaders computes the shown board's current lag, writes X-Board-Lag-Seconds
// and (when behind) X-Board-Notice headers, and returns the notice text.
//
// TODO: refresh lag, set X-Board-Lag-Seconds and X-Board-Notice, and return the notice.
func (n *nightShift) boardNoticeHeaders(ctx context.Context, w http.ResponseWriter) string {
	return ""
}

// serveSlowdown lets staff dial the outbound network slow-down switch up or down at
// runtime: POST /ops/slowdown {"delay_ms": 250}.
//
// TODO: parse JSON delay_ms, validate [0, 30000], update slowdown and metrics, reply JSON.
func (n *nightShift) serveSlowdown(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented", http.StatusNotImplemented)
}

// classifyOutcome turns a handler error into the low-cardinality Prometheus outcome label.
//
// TODO: map nil -> "ok", ClassMalformed -> "malformed", ClassPermanent -> "permanent",
// everything else -> "temporary".
func classifyOutcome(err error) string {
	return "ok"
}

func formatBoardText(notice string, rows []board.Row) string {
	var out string
	if notice != "" {
		out += "NOTICE: " + notice + "\n"
	}
	for _, r := range rows {
		out += fmt.Sprintf("%s  %-14s  %-5s  %d %s  due=%s  %s\n",
			r.Dispute, r.Status, r.Merchant, r.AmountCents, r.Currency,
			r.DueAt.UTC().Format(time.RFC3339), r.Needs)
	}
	return out
}
