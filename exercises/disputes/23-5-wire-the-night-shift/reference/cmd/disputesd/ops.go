package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/archive"
	"meridian/internal/board"
	"meridian/internal/chase"
	"meridian/internal/inbox"
	"meridian/internal/messaging"
	"meridian/internal/ops"
	"meridian/internal/outbox"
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

// collectSnapshot reads every subsystem that answers the four night-shift questions:
// outbox, inbox, chase, per-line broker lag, DEAD letters, board lag, archive disk and
// missing lines, circuit breaker state, and the slow-down switch.
func (n *nightShift) collectSnapshot(ctx context.Context) ops.Snapshot {
	now := n.now()
	var snap ops.Snapshot
	if n.breaker != nil {
		snap.BreakerState = int(n.breaker.State())
	}
	if n.slowdown != nil {
		snap.SlowdownDelay = n.slowdown.Delay()
	}
	if n.pool != nil {
		if s, err := outbox.Check(ctx, n.pool, now); err == nil {
			snap.OutboxWaiting = s.Waiting
			snap.OutboxOldestAge = s.OldestAge
			snap.OutboxRefusedLoud = s.RefusedLoud
		}
		if s, err := inbox.Check(ctx, n.pool, now); err == nil {
			snap.InboxUnfinished = s.Unfinished
			snap.InboxOldestAge = s.OldestAge
		}
		if s, err := chase.Check(ctx, n.pool, now); err == nil {
			snap.ChaseOverdue = s.Overdue
			snap.ChaseOldestOverdue = s.OldestOverdue
			snap.ChaseStuck = s.Stuck
		}
	}
	shownListener := ""
	if n.overview != nil {
		if shown, err := n.overview.Shown(ctx); err == nil && shown > 0 {
			shownListener = board.Listener(shown)
		}
	}
	if n.broker != nil {
		if lines, err := n.broker.Lag(ctx, now); err == nil {
			snap.Lines = make([]ops.LineStatus, 0, len(lines))
			for _, l := range lines {
				snap.Lines = append(snap.Lines, ops.LineStatus{
					Listener:   l.Listener,
					Line:       l.Line,
					Pending:    l.Pending,
					AckPending: l.AckPending,
					OldestAge:  l.OldestAge,
				})
				if shownListener != "" && l.Listener == shownListener && l.OldestAge > snap.BoardLag {
					snap.BoardLag = l.OldestAge
				}
			}
		}
		if dead, err := n.broker.DeadCounts(ctx); err == nil {
			snap.DeadLetters = dead
		}
	}
	if n.keeps != nil {
		snap.HasArchive = true
		snap.ArchiveMissing = int(n.keeps.missingLines.Load())
		if free, err := archive.FreeBytes(n.keeps.dir); err == nil {
			snap.ArchiveFreeBytes = free
		}
	}
	return snap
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
// and (when behind) X-Board-Notice headers, and returns the notice text for plain-text
// callers.
func (n *nightShift) boardNoticeHeaders(ctx context.Context, w http.ResponseWriter) string {
	lagCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	snap := n.refresh(lagCtx)
	secs := int64(math.Round(snap.BoardLag.Seconds()))
	if secs < 0 {
		secs = 0
	}
	w.Header().Set("X-Board-Lag-Seconds", strconv.FormatInt(secs, 10))
	notice := ops.BoardNotice(snap.BoardLag, cmp.Or(n.warnAfter, defaultBoardLagWarn))
	if notice != "" {
		w.Header().Set("X-Board-Notice", notice)
	}
	return notice
}

// serveSlowdown lets staff dial the outbound network slow-down switch up or down at
// runtime: POST /ops/slowdown {"delay_ms": 250}.
func (n *nightShift) serveSlowdown(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DelayMS int64 `json:"delay_ms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if body.DelayMS < 0 || body.DelayMS > 30_000 {
		http.Error(w, "delay_ms must be between 0 and 30000", http.StatusUnprocessableEntity)
		return
	}
	d := time.Duration(body.DelayMS) * time.Millisecond
	n.slowdown.Set(d)
	n.metrics.Apply(n.collectSnapshot(r.Context()))
	n.log.Warn("operator changed outbound slowdown", "delay", d)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"delay_ms": body.DelayMS})
}

// classifyOutcome turns a handler error into the low-cardinality Prometheus outcome label.
func classifyOutcome(err error) string {
	if err == nil {
		return "ok"
	}
	switch messaging.ClassOf(err) {
	case messaging.ClassMalformed:
		return "malformed"
	case messaging.ClassPermanent:
		return "permanent"
	default:
		return "temporary"
	}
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
