package messaging_test

import (
	"context"
	"testing"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// renamedDisputeOpened has a completely different Go struct name from
// contracts.DisputeOpened, yet shares the same wire EventName contract.
type renamedDisputeOpened struct {
	DisputeID  string `json:"dispute_id"`
	MerchantID string `json:"merchant_id"`
	Reason     string `json:"reason"`
}

func (renamedDisputeOpened) EventName() string { return "disputes.dispute_opened" }
func (e renamedDisputeOpened) About() string   { return e.DisputeID }

func TestStep15_5_TypedHandlersAndContractName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	bus := messaging.NewBus(8)
	defer bus.Close()

	// 1. Renaming the Go struct keeps the wire event name working without breaking listeners.
	got := make(chan renamedDisputeOpened, 4)
	if err := bus.Subscribe(ctx, "renamed", []string{messaging.EventSubject(renamedDisputeOpened{})},
		messaging.HandleEvent(func(_ context.Context, e renamedDisputeOpened) error {
			got <- e
			return nil
		})); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	first, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
		DisputeID: "D-17", MerchantID: "M-4", PaymentID: "P-88",
		AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
	}, time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NewEvent first: %v", err)
	}
	second, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
		DisputeID: "D-18", MerchantID: "M-4", // Reason intentionally empty to catch reused struct bugs
	}, time.Date(2027, time.March, 1, 9, 5, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NewEvent second: %v", err)
	}
	if err := bus.Publish(ctx, first); err != nil {
		t.Fatalf("publish first: %v", err)
	}
	if err := bus.Publish(ctx, second); err != nil {
		t.Fatalf("publish second: %v", err)
	}

	var e1, e2 renamedDisputeOpened
	select {
	case e1 = <-got:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for first decoded event from HandleEvent")
	}
	if e1.DisputeID != "D-17" || e1.Reason != "goods_not_received" {
		t.Fatalf("first decoded event = %+v, want D-17 goods_not_received", e1)
	}
	select {
	case e2 = <-got:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for second decoded event from HandleEvent")
	}
	if e2.DisputeID != "D-18" || e2.Reason != "" {
		t.Fatalf("second decoded event = %+v, want D-18 with empty Reason (must not reuse first struct)", e2)
	}

	// 2. Malformed JSON returns an error without invoking work.
	called := false
	h := messaging.HandleEvent(func(_ context.Context, _ contracts.DisputeOpened) error {
		called = true
		return nil
	})
	if err := h(ctx, messaging.Message{Subject: "event.disputes.dispute_opened", Data: []byte("{broken")}); err == nil {
		t.Fatal("HandleEvent accepted broken JSON; want decode error")
	}
	if called {
		t.Fatal("HandleEvent called work despite broken JSON")
	}

	// 3. HandleCommand decodes typed commands cleanly.
	var gotCmd contracts.PassEvidenceOn
	ch := messaging.HandleCommand(func(_ context.Context, c contracts.PassEvidenceOn) error {
		gotCmd = c
		return nil
	})
	cm, err := messaging.NewCommand(ctx, contracts.PassEvidenceOn{DisputeID: "D-17"}, time.Date(2027, time.March, 5, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NewCommand: %v", err)
	}
	if err := ch(ctx, cm); err != nil {
		t.Fatalf("HandleCommand: %v", err)
	}
	if gotCmd.DisputeID != "D-17" {
		t.Fatalf("got command %+v, want DisputeID D-17", gotCmd)
	}
}
