package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"meridian/api"
	"meridian/internal/await"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
)

func TestStep15_5_DisputesdPublishesEventsAndCorrelates(t *testing.T) {
	brokerSrv := natstest.Start(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Independent listener on the same NATS broker observes DisputeOpened and EvidenceSent.
	obs, err := messaging.Connect(ctx, brokerSrv.URL, messaging.Options{})
	if err != nil {
		t.Fatalf("observer connect: %v", err)
	}
	defer obs.Close()

	type openedNote struct {
		ev   contracts.DisputeOpened
		corr string
		raw  string
	}
	type sentNote struct {
		ev   contracts.EvidenceSent
		corr string
		raw  string
	}
	openedCh := make(chan openedNote, 4)
	sentCh := make(chan sentNote, 4)

	if err := obs.Subscribe(ctx, "test-opened", []string{messaging.EventSubject(contracts.DisputeOpened{})},
		func(hctx context.Context, m messaging.Message) error {
			return messaging.HandleEvent(func(_ context.Context, e contracts.DisputeOpened) error {
				openedCh <- openedNote{ev: e, corr: m.CorrelationID, raw: string(m.Data)}
				return nil
			})(hctx, m)
		}); err != nil {
		t.Fatalf("subscribe opened: %v", err)
	}
	if err := obs.Subscribe(ctx, "test-sent", []string{messaging.EventSubject(contracts.EvidenceSent{})},
		func(hctx context.Context, m messaging.Message) error {
			return messaging.HandleEvent(func(_ context.Context, e contracts.EvidenceSent) error {
				sentCh <- sentNote{ev: e, corr: m.CorrelationID, raw: string(m.Data)}
				return nil
			})(hctx, m)
		}); err != nil {
		t.Fatalf("subscribe sent: %v", err)
	}

	staffTok, staffEntry := httpapi.NewToken("staff")
	acmeTok, acmeEntry := httpapi.NewToken("M-4")
	tokens, err := httpapi.ParseTokens(staffEntry + "," + acmeEntry)
	if err != nil {
		t.Fatalf("tokens: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	fixedNow := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, ln, settings{
			natsURL: brokerSrv.URL,
			tokens:  tokens,
			now:     func() time.Time { return fixedNow },
			log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("disputesd shutdown: %v", err)
		}
	}()

	baseURL := "http://" + ln.Addr().String()
	staffClient := newBearerClient(t, baseURL, staffTok)
	acmeClient := newBearerClient(t, baseURL, acmeTok)

	// 1. Open a dispute -> DisputeOpened published with the HTTP response's X-Correlation-Id.
	openRes, err := staffClient.OpenDisputeWithResponse(ctx, api.NewDispute{
		MerchantID:  "M-4",
		PaymentID:   "P-88",
		AmountCents: 4250,
		Currency:    "USD",
		Reason:      "goods_not_received",
	})
	if err != nil || openRes.StatusCode() != http.StatusCreated || openRes.JSON201 == nil {
		t.Fatalf("OpenDispute: status=%d err=%v body=%s", openRes.StatusCode(), err, string(openRes.Body))
	}
	openCorr := openRes.HTTPResponse.Header.Get(messaging.CorrelationHeader)
	if openCorr == "" {
		t.Fatalf("POST /disputes response missing %s header (Correlate middleware not wired)", messaging.CorrelationHeader)
	}

	select {
	case got := <-openedCh:
		if got.ev.DisputeID != openRes.JSON201.ID || got.ev.MerchantID != "M-4" || got.ev.PaymentID != "P-88" || got.ev.AmountCents != 4250 || got.ev.Currency != "USD" || got.ev.Reason != "goods_not_received" {
			t.Fatalf("DisputeOpened payload mismatch: %+v", got.ev)
		}
		if !got.ev.EvidenceDueAt.Equal(openRes.JSON201.EvidenceDueAt) {
			t.Fatalf("DisputeOpened EvidenceDueAt = %v, want %v", got.ev.EvidenceDueAt, openRes.JSON201.EvidenceDueAt)
		}
		if got.corr != openCorr {
			t.Fatalf("DisputeOpened CorrelationID = %q, want HTTP header %q", got.corr, openCorr)
		}
	case <-time.After(patience()):
		inVain.Store(true)
		t.Fatal("timed out waiting for DisputeOpened on NATS")
	}

	// 2. Send evidence -> EvidenceSent published with IDs only (no personal delivery text) and correlation ID.
	secretAddress := "courier signed at 14 Harbour Street Flat 3"
	evRes, err := acmeClient.SendEvidenceWithResponse(ctx, openRes.JSON201.ID, api.Evidence{Text: secretAddress})
	if err != nil || evRes.StatusCode() != http.StatusOK {
		t.Fatalf("SendEvidence: status=%d err=%v", evRes.StatusCode(), err)
	}
	evCorr := evRes.HTTPResponse.Header.Get(messaging.CorrelationHeader)
	if evCorr == "" {
		t.Fatalf("POST /disputes/{id}/evidence missing %s header", messaging.CorrelationHeader)
	}

	select {
	case got := <-sentCh:
		if got.ev.DisputeID != openRes.JSON201.ID || got.ev.MerchantID != "M-4" {
			t.Fatalf("EvidenceSent payload mismatch: %+v", got.ev)
		}
		if strings.Contains(got.raw, "Harbour Street") {
			t.Fatalf("EvidenceSent leaked personal evidence text into event payload: %s", got.raw)
		}
		if got.corr != evCorr {
			t.Fatalf("EvidenceSent CorrelationID = %q, want HTTP header %q", got.corr, evCorr)
		}
	case <-time.After(patience()):
		inVain.Store(true)
		t.Fatal("timed out waiting for EvidenceSent on NATS")
	}

	// 3. Refused second evidence submission publishes nothing.
	dupRes, err := acmeClient.SendEvidenceWithResponse(ctx, openRes.JSON201.ID, api.Evidence{Text: "second try"})
	if err != nil || dupRes.StatusCode() != http.StatusConflict {
		t.Fatalf("duplicate SendEvidence: status=%d err=%v, want 409", dupRes.StatusCode(), err)
	}
	select {
	case extra := <-sentCh:
		t.Fatalf("refused SendEvidence published unexpected event: %+v", extra.ev)
	case <-time.After(250 * time.Millisecond):
	}
}

func TestStep15_5_WithoutNATSURLUsesBusAndWarns(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, staffEntry := httpapi.NewToken("staff")
	tokens, err := httpapi.ParseTokens(staffEntry)
	if err != nil {
		t.Fatalf("tokens: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var logs bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, ln, settings{
			tokens: tokens,
			now:    func() time.Time { return time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC) },
			log:    slog.New(slog.NewTextHandler(&logs, nil)),
		})
	}()
	// Wait for healthz, then stop cleanly.
	soon(t, func() error {
		resp, err := http.Get("http://" + ln.Addr().String() + "/healthz")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("GET /healthz returned %d; want 200", resp.StatusCode)
		}
		return nil
	})
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run without NATS_URL: %v", err)
	}
	if !strings.Contains(logs.String(), "NATS_URL") {
		t.Fatalf("expected warning mentioning NATS_URL when unset; logs:\n%s", logs.String())
	}
}

func newBearerClient(t *testing.T, baseURL, token string) *api.ClientWithResponses {
	t.Helper()
	c, err := api.NewClientWithResponses(baseURL,
		api.WithHTTPClient(&http.Client{Timeout: 5 * time.Second}),
		api.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			r.Header.Set("Authorization", "Bearer "+token)
			return nil
		}))
	if err != nil {
		t.Fatalf("new api client: %v", err)
	}
	return c
}

// inVain says that a test has waited for something that never came.
var inVain atomic.Bool

// patience is how long a test waits for what happens by itself. A slow computer gets
// plenty of time. But once we've waited in vain, it isn't slowness, and the other tests
// don't have to take as long.
func patience() time.Duration {
	if inVain.Load() {
		return 2 * time.Second
	}
	return 20 * time.Second
}

// soon waits until check returns nil.
func soon(t *testing.T, check func() error) {
	t.Helper()
	came := false
	defer func() {
		if !came {
			inVain.Store(true)
		}
	}()
	await.NoError(t, patience(), check)
	came = true
}
