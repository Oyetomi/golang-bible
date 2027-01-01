package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"meridian/api"
	"meridian/internal/board"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
	"meridian/internal/network/fakenet"
	"meridian/internal/ops"
	"meridian/internal/pgtest"
)

func TestEndToEndTraceInMemory(t *testing.T) {
	t.Parallel()
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	var s *service
	fake := fakenet.New(func() time.Time { return s.clock.now() })
	netSrv := httptest.NewServer(fake)
	t.Cleanup(netSrv.Close)

	s = startService(t, watching, func(with *setup) {
		with.natsURL = natstest.Start(t).URL
		with.traces = tp
		with.networkURL, with.networkKey, with.networkHTTP = netSrv.URL, "test-key", netSrv.Client()
		with.networkEvery = 50 * time.Millisecond
	})

	fake.Chargeback(fakenet.Example)
	soon(t, func() error {
		if got, err := s.staff.GetDisputeWithResponse(t.Context(), "D-1"); err != nil || got.JSON200 == nil {
			return fmt.Errorf("D-1 not open yet: %v", err)
		}
		return nil
	})

	const secretText = "signed by Jane Doe, card 4242-9999"
	res, err := s.acme.SendEvidenceWithResponse(t.Context(), "D-1", api.Evidence{Text: secretText})
	if err != nil || res.JSON200 == nil {
		t.Fatalf("send evidence: %v, %s", err, said(res))
	}
	wantTraceID := res.HTTPResponse.Header.Get("X-Trace-Id")
	if wantTraceID == "" {
		t.Fatal("POST /disputes/D-1/evidence returned no X-Trace-Id header")
	}

	soon(t, func() error {
		if got := fake.Evidence("88-1042"); !slices.Equal(got, []string{secretText}) {
			return fmt.Errorf("network has %q; waiting for evidence", got)
		}
		return nil
	})

	// Wait for the consumer span to end and verify the full unbroken trace in memory.
	soon(t, func() error {
		spans := exp.GetSpans()
		var sawHTTP, sawDB, sawPublish, sawHandle, sawPassOn bool
		for _, sp := range spans {
			for _, a := range sp.Attributes {
				if strings.Contains(a.Value.Emit(), "Jane Doe") || strings.Contains(a.Value.Emit(), "4242-9999") {
					t.Fatalf("span %q leaked customer secret in attribute %s=%q", sp.Name, a.Key, a.Value.Emit())
				}
			}
			if sp.SpanContext.TraceID().String() != wantTraceID {
				continue
			}
			switch {
			case sp.Name == "POST /disputes/{id}/evidence":
				sawHTTP = true
			case strings.HasPrefix(sp.Name, "pgx "):
				sawDB = true
			case sp.Name == "publish event.disputes.evidence_sent":
				sawPublish = true
			case sp.Name == "handle event.disputes.evidence_sent":
				sawHandle = true
			case sp.Name == "handle command.network.pass_evidence_on":
				sawPassOn = true
			}
		}
		if !sawHTTP || !sawDB || !sawPublish || !sawHandle || !sawPassOn {
			return fmt.Errorf("trace %s incomplete: http=%v db=%v publish=%v handle=%v passOn=%v",
				wantTraceID, sawHTTP, sawDB, sawPublish, sawHandle, sawPassOn)
		}
		return nil
	})
}

func TestNightShiftMetricsBoardBannerAndSlowdown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := startService(t, quickly, func(with *setup) {
		with.natsURL = natstest.Start(t).URL
		with.archiveDir = dir
		with.archivePause = 10 * time.Millisecond
		with.boardEvery = 20 * time.Millisecond
		with.opsEvery = 50 * time.Millisecond
		with.boardLagWarn = 5 * time.Second
	})

	// /metrics is staff-only.
	if code, _ := s.page(t, "/metrics", acmeToken); code != http.StatusForbidden {
		t.Fatalf("GET /metrics as merchant returned %d; want 403", code)
	}

	// Trigger a counted refusal (404 not_found) and an open dispute (handler turns + archive).
	_, _ = s.staff.GetDisputeWithResponse(t.Context(), "D-999")
	d := s.open(t)
	s.says(t, d.ID, "needs_evidence, round 1, held 4250, early 0, network has round 0.")

	soon(t, func() error {
		code, body := s.page(t, "/metrics", staffToken)
		if code != http.StatusOK {
			return fmt.Errorf("GET /metrics returned %d", code)
		}
		for _, want := range []string{
			`meridian_http_refusals_total{code="not_found",kind="not found"} 1`,
			`meridian_handler_turns_total{listener="notify",outcome="ok"}`,
			`meridian_outbox_waiting_rows 0`,
			`meridian_chase_overdue 0`,
			`meridian_archive_disk_free_bytes`,
			`meridian_archive_delay_seconds`,
			`meridian_board_lag_seconds`,
			`meridian_network_breaker_state 0`,
		} {
			if !strings.Contains(body, want) {
				return fmt.Errorf("GET /metrics missing %q", want)
			}
		}
		if strings.Contains(body, `"D-1"`) || strings.Contains(body, `"M-4"`) {
			t.Fatalf("GET /metrics leaked high-cardinality dispute or merchant ID:\n%s", body)
		}
		return nil
	})

	// GET /board carries X-Board-Lag-Seconds and stays clean when caught up.
	baseURL := strings.TrimSuffix(s.staff.ClientInterface.(*api.Client).Server, "/")
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, baseURL+"/board?format=text", nil)
	req.Header.Set("Authorization", "Bearer "+staffToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	textBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Board-Lag-Seconds") == "" {
		t.Fatalf("GET /board?format=text status=%d X-Board-Lag-Seconds=%q", resp.StatusCode, resp.Header.Get("X-Board-Lag-Seconds"))
	}
	if !strings.Contains(string(textBody), d.ID) {
		t.Errorf("plain-text board missing %s:\n%s", d.ID, string(textBody))
	}

	// POST /ops/slowdown changes delay at runtime for staff and refuses merchants.
	postSlow := func(token, payload string) int {
		r, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, baseURL+"/ops/slowdown", strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		got, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		got.Body.Close()
		return got.StatusCode
	}
	if code := postSlow(acmeToken, `{"delay_ms":150}`); code != http.StatusForbidden {
		t.Errorf("POST /ops/slowdown as merchant returned %d; want 403", code)
	}
	if code := postSlow(staffToken, `{"delay_ms":150}`); code != http.StatusOK {
		t.Fatalf("POST /ops/slowdown as staff returned %d; want 200", code)
	}
	_, metricsBody := s.page(t, "/metrics", staffToken)
	if !strings.Contains(metricsBody, `meridian_slowdown_delay_seconds 0.15`) {
		t.Errorf("slowdown metric not updated to 0.15s:\n%s", metricsBody)
	}
}

func TestNetworkCircuitBreakerStopsHammering(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	var s *service
	fake := fakenet.New(func() time.Time { return s.clock.now() })
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Let notices through so disputes open, but return 503 on every evidence submission.
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/rebuttal") {
			hits.Add(1)
			http.Error(w, "card network down", http.StatusServiceUnavailable)
			return
		}
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(flaky.Close)

	s = startService(t, watching, func(with *setup) {
		with.natsURL = natstest.Start(t).URL
		with.networkURL, with.networkKey, with.networkHTTP = flaky.URL, "test-key", flaky.Client()
		with.networkEvery = 40 * time.Millisecond
		with.breakerThreshold = 3
		with.breakerCooldown = 30 * time.Second
		with.brokerOpts.RetryAfter = 30 * time.Millisecond
	})

	fake.Chargeback(fakenet.Example)
	soon(t, func() error {
		if got, err := s.staff.GetDisputeWithResponse(t.Context(), "D-1"); err != nil || got.JSON200 == nil {
			return fmt.Errorf("D-1 not open yet: %v", err)
		}
		return nil
	})
	s.answer(t, "D-1")

	soon(t, func() error {
		_, body := s.page(t, "/metrics", staffToken)
		if !strings.Contains(body, `meridian_network_breaker_state 2`) {
			return fmt.Errorf("waiting for circuit breaker to open (hits=%d)", hits.Load())
		}
		if !strings.Contains(body, `meridian_network_breaker_rejected_total`) || strings.Contains(body, `meridian_network_breaker_rejected_total 0`) {
			return fmt.Errorf("waiting for breaker to reject at least one retry fast")
		}
		return nil
	})

	// Once open, the breaker must have stopped at 3 downstream hits rather than hammering endlessly.
	if got := hits.Load(); got != 3 {
		t.Errorf("downstream card network received %d hits after threshold=3; want exactly 3", got)
	}
}

func TestBoardStaleBannerAtTop(t *testing.T) {
	t.Parallel()
	b2, err := messaging.Connect(t.Context(), natstest.Start(t).URL, messaging.Options{})
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	t.Cleanup(func() {
		close(release)
		b2.Close()
	})

	base := time.Date(2027, time.March, 5, 3, 0, 0, 0, time.UTC)
	if err := b2.Subscribe(t.Context(), "board-99", []string{"event.disputes.dispute_opened"}, func(ctx context.Context, m messaging.Message) error {
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ev, _ := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: "D-99", MerchantID: "M-4"}, base)
	if err := b2.Publish(t.Context(), ev); err != nil {
		t.Fatal(err)
	}

	pool := pgtest.Pool(t)
	if err := board.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO board_shown (edition) VALUES (99)`); err != nil {
		t.Fatal(err)
	}
	ns := &nightShift{
		metrics:   ops.NewMetrics(),
		broker:    b2,
		now:       func() time.Time { return base.Add(45 * time.Second) },
		warnAfter: 10 * time.Second,
	}
	ns.overview = &staffBoard{Board: board.New(pool), mine: 99, now: ns.now}
	ns.overview.notice = ns.boardNoticeHeaders

	soon(t, func() error {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/board?format=text", nil)
		ns.overview.ServeHTTP(rec, req)
		if !strings.Contains(rec.Header().Get("X-Board-Notice"), "45 seconds behind") {
			return fmt.Errorf("X-Board-Notice = %q; want warning saying 45 seconds behind", rec.Header().Get("X-Board-Notice"))
		}
		firstLine, _, _ := strings.Cut(rec.Body.String(), "\n")
		if !strings.HasPrefix(firstLine, "NOTICE: The board is 45 seconds behind.") {
			return fmt.Errorf("first line of GET /board?format=text = %q; want NOTICE banner at top", firstLine)
		}
		return nil
	})
}
