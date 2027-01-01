package ops_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/archive"
	"meridian/internal/await"
	"meridian/internal/chase"
	"meridian/internal/inbox"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
	"meridian/internal/ops"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

func TestFourNightShiftQuestionsMetrics(t *testing.T) {
	t.Parallel()
	m := ops.NewMetrics()
	m.RecordTurn("notify", "ok", 12*time.Millisecond)
	m.RecordTurn("network", "temporary", 150*time.Millisecond)
	m.RecordRefusal("refused", "too_late")
	m.RecordBreakerRejected()
	m.RecordArchiveDelay(450 * time.Millisecond)

	m.Apply(ops.Snapshot{
		OutboxWaiting:      7,
		OutboxOldestAge:    95 * time.Second,
		OutboxRefusedLoud:  2,
		InboxUnfinished:    1,
		InboxOldestAge:     40 * time.Second,
		ChaseOverdue:       3,
		ChaseOldestOverdue: 180 * time.Second,
		ChaseStuck:         1,
		Lines: []ops.LineStatus{
			{Listener: "notify", Line: "notify-p0", Pending: 0, OldestAge: 0},
			{Listener: "notify", Line: "notify-p3", Pending: 4, OldestAge: 120 * time.Second},
		},
		DeadLetters:      map[string]int{"network": 2},
		BoardLag:         45 * time.Second,
		ArchiveMissing:   1,
		ArchiveFreeBytes: 1 << 30,
		HasArchive:       true,
		BreakerState:     2,
		SlowdownDelay:    250 * time.Millisecond,
	})

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics returned %d", rec.Code)
	}
	body := rec.Body.String()

	for _, want := range []string{
		`meridian_handler_turns_total{listener="notify",outcome="ok"} 1`,
		`meridian_handler_turns_total{listener="network",outcome="temporary"} 1`,
		`meridian_http_refusals_total{code="too_late",kind="refused"} 1`,
		`meridian_outbox_waiting_rows 7`,
		`meridian_outbox_oldest_waiting_seconds 95`,
		`meridian_outbox_refused_rows 2`,
		`meridian_inbox_unfinished_rows 1`,
		`meridian_chase_overdue 3`,
		`meridian_chase_oldest_overdue_seconds 180`,
		`meridian_chase_stuck 1`,
		`meridian_broker_line_oldest_seconds{line="notify-p3",listener="notify"} 120`,
		`meridian_broker_line_oldest_seconds{line="notify-p0",listener="notify"} 0`,
		`meridian_dead_letters{listener="network"} 2`,
		`meridian_board_lag_seconds 45`,
		`meridian_archive_delay_seconds 0.45`,
		`meridian_archive_missing_lines 1`,
		`meridian_network_breaker_state 2`,
		`meridian_network_breaker_rejected_total 1`,
		`meridian_slowdown_delay_seconds 0.25`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q\nfull output:\n%s", want, body)
		}
	}

	// Clearing a dead letter must drop the gauge back to 0 so alerts resolve.
	m.Apply(ops.Snapshot{DeadLetters: map[string]int{}})
	rec = httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec.Body.String(), `meridian_dead_letters{listener="network"} 0`) {
		t.Errorf("clearing DEAD did not reset meridian_dead_letters{listener=\"network\"} back to 0")
	}

	if got := ops.BoardNotice(5*time.Second, 10*time.Second); got != "" {
		t.Errorf("fresh board (5s <= 10s) got notice %q; want empty", got)
	}
	if got := ops.BoardNotice(45*time.Second, 10*time.Second); !strings.Contains(got, "45 seconds behind") {
		t.Errorf("stale board notice is %q; want a warning naming 45 seconds behind", got)
	}
}

func TestPerLineLagAndSubsystemChecks(t *testing.T) {
	t.Parallel()
	pool := pgtest.Pool(t)
	if err := errors.Join(outbox.Migrate(t.Context(), pool), inbox.Migrate(t.Context(), pool), chase.Migrate(t.Context(), pool)); err != nil {
		t.Fatal(err)
	}

	base := time.Date(2027, time.March, 5, 10, 0, 0, 0, time.UTC)

	// 1. Outbox: one waiting row refused 5 times, 3 minutes old.
	m1, err := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: "D-17", MerchantID: "M-4", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received"}, base)
	if err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		return outbox.Write(t.Context(), tx, "D-17", m1)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE outbox SET refused = 5 WHERE id = $1`, m1.ID); err != nil {
		t.Fatal(err)
	}
	osStatus, err := outbox.Check(t.Context(), pool, base.Add(3*time.Minute))
	if err != nil || osStatus.Waiting != 1 || osStatus.RefusedLoud != 1 || osStatus.OldestAge != 3*time.Minute {
		t.Fatalf("outbox.Check = %+v, err=%v; want Waiting=1 RefusedLoud=1 OldestAge=3m", osStatus, err)
	}

	// 2. Inbox: one unfinished row without done_at.
	if _, err := pool.Exec(t.Context(), `INSERT INTO inbox (listener, message_id, began_at) VALUES ('notify', 'm-unfinished', $1)`, base); err != nil {
		t.Fatal(err)
	}
	inStatus, err := inbox.Check(t.Context(), pool, base.Add(2*time.Minute))
	if err != nil || inStatus.Unfinished != 1 || inStatus.OldestAge != 2*time.Minute {
		t.Fatalf("inbox.Check = %+v, err=%v; want Unfinished=1 OldestAge=2m", inStatus, err)
	}

	// 3. Chase: one overdue reminder and one stuck round.
	keeper := chase.NewKeeper(pool, func(context.Context, pgx.Tx, chase.Chase, chase.Order) error { return nil })
	c1 := chase.Start(chase.Round{Dispute: "D-17", Number: 1}, "M-4", base.Add(7*24*time.Hour), base.Add(14*24*time.Hour), base)
	if err := keeper.Open(t.Context(), "open-1", c1); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE chases SET wake_at = $1 WHERE dispute = 'D-17'`, base.Add(-90*time.Second)); err != nil {
		t.Fatal(err)
	}
	chStatus, err := chase.Check(t.Context(), pool, base)
	if err != nil || chStatus.Overdue != 1 || chStatus.OldestOverdue != 90*time.Second {
		t.Fatalf("chase.Check = %+v, err=%v; want Overdue=1 OldestOverdue=90s", chStatus, err)
	}

	// 4. Broker per-line lag: eight lines, ONLY D-17's line is stuck, the other seven are healthy.
	broker, err := messaging.Connect(t.Context(), natstest.Start(t).URL, messaging.Options{
		RetryAfter: 50 * time.Millisecond,
		Tries:      2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(broker.Close)

	stuckLine := fmt.Sprintf("ordered-p%d", messaging.PartitionOf("D-17"))
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	if err := broker.SubscribeInOrder(t.Context(), "ordered", []string{"event.disputes.dispute_opened"}, func(ctx context.Context, m messaging.Message) error {
		if m.About == "D-17" {
			<-release
			return nil
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Publish one stuck event on D-17's partition (aged 2 minutes) and one healthy event on another partition.
	otherID := "D-18"
	for messaging.PartitionOf(otherID) == messaging.PartitionOf("D-17") {
		otherID += "x"
	}
	stuckMsg, _ := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: "D-17"}, base)
	otherMsg, _ := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: otherID}, base.Add(time.Minute))
	if err := broker.Publish(t.Context(), stuckMsg); err != nil {
		t.Fatal(err)
	}
	if err := broker.Publish(t.Context(), otherMsg); err != nil {
		t.Fatal(err)
	}

	await.NoError(t, 5*time.Second, func() error {
		lines, err := broker.Lag(t.Context(), base.Add(2*time.Minute))
		if err != nil {
			return err
		}
		var sawStuck bool
		for _, l := range lines {
			if l.Line == stuckLine {
				if l.AckPending == 1 && l.OldestAge == 2*time.Minute {
					sawStuck = true
				}
			} else if l.Listener == "ordered" && (l.Pending > 0 || l.AckPending > 0) {
				return fmt.Errorf("healthy line %s still has pending=%d ack=%d", l.Line, l.Pending, l.AckPending)
			}
		}
		if !sawStuck {
			return fmt.Errorf("stuck line %s not showing AckPending=1 OldestAge=2m yet: %+v", stuckLine, lines)
		}
		return nil
	})

	// 5. Archive free bytes on temp folder.
	free, err := archive.FreeBytes(t.TempDir())
	if err != nil || free == 0 {
		t.Errorf("archive.FreeBytes returned %d, err=%v; want > 0", free, err)
	}
}
