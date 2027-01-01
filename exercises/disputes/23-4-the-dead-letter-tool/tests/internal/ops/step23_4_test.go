package ops_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"meridian/internal/await"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
	"meridian/internal/ops"
)

type brokerDeadStore struct{ broker *messaging.Broker }

func (s brokerDeadStore) ListDead(ctx context.Context) ([]ops.DeadLetter, error) {
	var out []ops.DeadLetter
	for l, err := range s.broker.Letters(ctx) {
		if err != nil {
			return nil, err
		}
		out = append(out, ops.DeadLetter{
			Number: l.Number, Listener: l.Listener, Subject: l.Subject, About: l.About,
			Class: string(l.Class), Reason: l.Reason, Tries: l.Tries, Returns: l.Returns, PutAside: l.PutAside,
		})
	}
	return out, nil
}

func (s brokerDeadStore) SendBack(ctx context.Context, number uint64) error {
	return s.broker.SendBack(ctx, number)
}

func TestDeadLetterToolInspectDryRunAndCappedReplay(t *testing.T) {
	t.Parallel()
	broker, err := messaging.Connect(t.Context(), natstest.Start(t).URL, messaging.Options{
		RetryAfter: 10 * time.Millisecond,
		Tries:      1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(broker.Close)

	failNotify := true
	replayed := make(chan string, 4)
	if err := broker.Subscribe(t.Context(), "notify", []string{"event.disputes.dispute_opened"}, func(ctx context.Context, m messaging.Message) error {
		if failNotify {
			return messaging.Permanent(errors.New("no mail address for M-9"))
		}
		replayed <- m.About
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := broker.Subscribe(t.Context(), "network", []string{"command.network.pass_evidence_on"}, func(ctx context.Context, m messaging.Message) error {
		return messaging.Permanent(errors.New("too late at network"))
	}); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2027, time.March, 5, 3, 0, 0, 0, time.UTC)
	for _, id := range []string{"D-31", "D-32"} {
		ev, _ := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: id, MerchantID: "M-9"}, now)
		if err := broker.Publish(t.Context(), ev); err != nil {
			t.Fatal(err)
		}
	}
	cmd, _ := messaging.NewCommand(t.Context(), contracts.PassEvidenceOn{DisputeID: "D-33"}, now)
	if err := broker.Publish(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}

	store := brokerDeadStore{broker}
	await.NoError(t, 5*time.Second, func() error {
		counts, err := broker.DeadCounts(t.Context())
		if err != nil {
			return err
		}
		if counts["notify"] != 2 || counts["network"] != 1 {
			return errors.New("waiting for 2 notify and 1 network letters in DEAD")
		}
		return nil
	})

	sum, err := ops.InspectDead(t.Context(), store, "notify", 10, time.Now().Add(time.Minute))
	if err != nil || sum.Total != 2 || sum.ByListener["notify"] != 2 || sum.ByListener["network"] != 1 {
		t.Fatalf("InspectDead(notify) = %+v, err=%v", sum, err)
	}
	var buf bytes.Buffer
	ops.WriteDeadSummary(&buf, sum, time.Now().Add(time.Minute))
	if !strings.Contains(buf.String(), "D-31") || !strings.Contains(buf.String(), "notify") {
		t.Errorf("summary output missing expected fields:\n%s", buf.String())
	}

	// Safety guardrails: uncapped or all-listener bulk replay must be refused.
	if _, err := ops.ReplayDead(t.Context(), store, ops.ReplayOptions{}); err == nil {
		t.Error("ReplayDead with empty options succeeded; want refusal to protect against accidental flood")
	}
	if _, err := ops.ReplayDead(t.Context(), store, ops.ReplayOptions{Listener: "notify", Limit: 0}); err == nil {
		t.Error("ReplayDead with Limit=0 succeeded; want refusal requiring an explicit safety cap")
	}

	// Dry-run reports matching sequence numbers without removing anything from DEAD.
	dry, err := ops.ReplayDead(t.Context(), store, ops.ReplayOptions{Listener: "notify", Limit: 1, DryRun: true})
	if err != nil || len(dry) != 1 {
		t.Fatalf("dry-run returned %v, err=%v; want 1 sequence", dry, err)
	}
	counts, _ := broker.DeadCounts(t.Context())
	if counts["notify"] != 2 {
		t.Fatalf("dry-run modified DEAD: notify=%d; want 2", counts["notify"])
	}

	// Fix notify and send back ONE canary letter using --limit 1.
	failNotify = false
	sent, err := ops.ReplayDead(t.Context(), store, ops.ReplayOptions{Listener: "notify", Limit: 1})
	if err != nil || len(sent) != 1 {
		t.Fatalf("canary ReplayDead returned %v, err=%v; want 1", sent, err)
	}
	await.NoError(t, 5*time.Second, func() error {
		select {
		case <-replayed:
			return nil
		default:
			return context.DeadlineExceeded
		}
	})
	counts, _ = broker.DeadCounts(t.Context())
	if counts["notify"] != 1 || counts["network"] != 1 {
		t.Errorf("after 1 canary replay, DEAD counts = %v; want notify=1, network=1", counts)
	}
}
