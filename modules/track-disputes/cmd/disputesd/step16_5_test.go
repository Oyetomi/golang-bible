package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"meridian/api"
	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/failure"
	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
	"meridian/internal/network"
	"meridian/internal/network/fakenet"
	"meridian/internal/notify"
)

func TestStep16_5_ErrorClassification(t *testing.T) {
	t.Parallel()
	noAddr := &failure.Error{Kind: failure.KindRefused, Code: "no_mail_address", Text: "merchant has no mail address"}

	notifyCases := []struct {
		name string
		err  error
		want messaging.Class
	}{
		{"invalid is permanent", &failure.Error{Kind: failure.KindInvalid, Code: "bad"}, messaging.ClassPermanent},
		{"forbidden is permanent", disputes.ErrNotAllowed, messaging.ClassPermanent},
		{"refused is permanent", noAddr, messaging.ClassPermanent},
		{"conflict is temporary", disputes.ErrBusy, messaging.ClassTemporary},
		{"broken is temporary", &failure.Error{Kind: failure.KindBroken, Code: "db"}, messaging.ClassTemporary},
		{"unmarked error is temporary", errors.New("503 mail server down"), messaging.ClassTemporary},
	}
	for _, tc := range notifyCases {
		got := messaging.ClassOf(classifyNotify(tc.err))
		if got != tc.want {
			t.Errorf("classifyNotify(%s) class = %q; want %q", tc.name, got, tc.want)
		}
	}

	netCases := []struct {
		name string
		err  error
		want messaging.Class
	}{
		{"network.ErrUnavailable is temporary", network.ErrUnavailable, messaging.ClassTemporary},
		{"disputes.ErrNotFound is temporary (may arrive early)", disputes.ErrNotFound, messaging.ClassTemporary},
		{"network.ErrTooLate is permanent", network.ErrTooLate, messaging.ClassPermanent},
		{"network.ErrRefused is permanent", network.ErrRefused, messaging.ClassPermanent},
		{"network.ErrUnreadable is permanent", network.ErrUnreadable, messaging.ClassPermanent},
		{"disputes.ErrNoEvidence is permanent", disputes.ErrNoEvidence, messaging.ClassPermanent},
		{"disputes.ErrBusy is temporary", disputes.ErrBusy, messaging.ClassTemporary},
	}
	for _, tc := range netCases {
		got := messaging.ClassOf(classifyNetwork(tc.err))
		if got != tc.want {
			t.Errorf("classifyNetwork(%s) class = %q; want %q", tc.name, got, tc.want)
		}
	}
}

// selectiveMail lets tests reject one merchant permanently (e.g. missing email address)
// or simulate a temporary mail-server outage for every merchant.
type selectiveMail struct {
	mu          sync.Mutex
	noAddress   map[string]bool
	outageErr   error
	sent        []notify.Letter
	attemptsFor map[string]int
}

func (m *selectiveMail) Send(_ context.Context, l notify.Letter) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.attemptsFor == nil {
		m.attemptsFor = map[string]int{}
	}
	m.attemptsFor[l.Merchant]++
	if m.outageErr != nil {
		return m.outageErr
	}
	if m.noAddress[l.Merchant] {
		return &failure.Error{
			Kind: failure.KindRefused,
			Code: "no_mail_address",
			Text: "merchant " + l.Merchant + " has no mail address on file",
		}
	}
	m.sent = append(m.sent, l)
	return nil
}

func (m *selectiveMail) letters() []notify.Letter {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.sent)
}

func (m *selectiveMail) attempts(merchant string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.attemptsFor[merchant]
}

func (m *selectiveMail) setAddress(merchant string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.noAddress == nil {
		m.noAddress = map[string]bool{}
	}
	m.noAddress[merchant] = !ok
}

func (m *selectiveMail) setOutage(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.outageErr = err
}

func TestStep16_5_PermanentFailureToDeadLetterAndSendBack(t *testing.T) {
	brokerSrv := natstest.Start(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mail := &selectiveMail{noAddress: map[string]bool{"M-9": true}}
	staffTok, staffEntry := httpapi.NewToken("staff")
	tokens, err := httpapi.ParseTokens(staffEntry)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, ln, settings{
			natsURL: brokerSrv.URL,
			brokerOpts: messaging.Options{
				RetryAfter:   20 * time.Millisecond,
				LongestPause: 80 * time.Millisecond,
				Tries:        5,
			},
			tokens: tokens,
			now:    func() time.Time { return time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC) },
			log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
			mail:   mail,
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("shutdown: %v", err)
		}
	}()

	staff := newBearerClient(t, "http://"+ln.Addr().String(), staffTok)

	// Open a dispute for M-9 (no mail address -> permanent) and M-4 (healthy).
	bad, err := staff.OpenDisputeWithResponse(ctx, api.NewDispute{
		MerchantID: "M-9", PaymentID: "P-901", AmountCents: 6400, Currency: "JPY", Reason: "goods_not_received",
	})
	if err != nil || bad.JSON201 == nil {
		t.Fatalf("open M-9: %v status=%d", err, bad.StatusCode())
	}
	good, err := staff.OpenDisputeWithResponse(ctx, api.NewDispute{
		MerchantID: "M-4", PaymentID: "P-902", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
	})
	if err != nil || good.JSON201 == nil {
		t.Fatalf("open M-4: %v status=%d", err, good.StatusCode())
	}

	// M-4 is mailed right away, and M-9 goes straight to DEAD after 1 try.
	soon(t, func() error {
		ls := mail.letters()
		if len(ls) != 1 || ls[0].Merchant != "M-4" {
			return fmt.Errorf("got %d letters (%v); want 1 for M-4", len(ls), ls)
		}
		return nil
	})

	inspector, err := messaging.Connect(ctx, brokerSrv.URL, messaging.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	defer inspector.Close()

	var deadLetter messaging.Letter
	soon(t, func() error {
		for l, err := range inspector.Letters(ctx) {
			if err != nil {
				return err
			}
			deadLetter = l
			return nil
		}
		return errors.New("DEAD has no letter yet")
	})
	if deadLetter.Listener != "notify" || deadLetter.Class != messaging.ClassPermanent || deadLetter.Tries != 1 {
		t.Fatalf("DEAD letter = {listener:%s class:%s tries:%d}; want notify permanent 1",
			deadLetter.Listener, deadLetter.Class, deadLetter.Tries)
	}
	if !strings.Contains(deadLetter.Reason, bad.JSON201.ID) {
		t.Errorf("DEAD reason %q should name dispute %s", deadLetter.Reason, bad.JSON201.ID)
	}
	if got := mail.attempts("M-9"); got != 1 {
		t.Errorf("permanent failure was attempted %d times; want 1", got)
	}

	// Fix M-9's mail address and send the letter back -> M-9 gets mailed and DEAD is empty.
	mail.setAddress("M-9", true)
	if err := inspector.SendBack(ctx, deadLetter.Number); err != nil {
		t.Fatalf("SendBack: %v", err)
	}
	soon(t, func() error {
		ls := mail.letters()
		if len(ls) != 2 || ls[1].Merchant != "M-9" {
			return fmt.Errorf("got %d letters; want M-9 mailed second", len(ls))
		}
		return nil
	})
	// Check DEAD is now empty.
	for l, err := range inspector.Letters(ctx) {
		t.Fatalf("expected DEAD to be empty after SendBack, found letter %d (err=%v)", l.Number, err)
	}
}

func TestStep16_5_TemporaryOutageRecoversWithZeroDeadLetters(t *testing.T) {
	brokerSrv := natstest.Start(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mail := &selectiveMail{outageErr: errors.New("503 mail server restarting")}
	staffTok, staffEntry := httpapi.NewToken("staff")
	tokens, err := httpapi.ParseTokens(staffEntry)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, ln, settings{
			natsURL: brokerSrv.URL,
			brokerOpts: messaging.Options{
				RetryAfter:   30 * time.Millisecond,
				LongestPause: 100 * time.Millisecond,
				Tries:        10,
			},
			tokens: tokens,
			now:    func() time.Time { return time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC) },
			log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
			mail:   mail,
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("shutdown: %v", err)
		}
	}()

	staff := newBearerClient(t, "http://"+ln.Addr().String(), staffTok)
	for i := range 3 {
		res, err := staff.OpenDisputeWithResponse(ctx, api.NewDispute{
			MerchantID: "M-4", PaymentID: fmt.Sprintf("P-out-%d", i), AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		})
		if err != nil || res.JSON201 == nil {
			t.Fatalf("open %d: %v status=%d", i, err, res.StatusCode())
		}
	}

	// Mail server comes back after a short outage.
	time.Sleep(120 * time.Millisecond)
	mail.setOutage(nil)

	soon(t, func() error {
		if n := len(mail.letters()); n != 3 {
			return fmt.Errorf("got %d letters; want 3", n)
		}
		return nil
	})

	inspector, err := messaging.Connect(ctx, brokerSrv.URL, messaging.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	defer inspector.Close()
	for l, err := range inspector.Letters(ctx) {
		t.Fatalf("expected 0 DEAD letters after temporary outage, found letter %d (err=%v)", l.Number, err)
	}
}

func TestStep16_5_NetworkListenerRetriesTemporaryPartnerFailure(t *testing.T) {
	brokerSrv := natstest.Start(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	march1 := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	clk := &clock{at: march1}
	fake := fakenet.New(clk.now)
	fake.Chargeback(fakenet.Example)
	netSrv := httptest.NewServer(fake)
	defer netSrv.Close()

	staffTok, staffEntry := httpapi.NewToken("staff")
	acmeTok, acmeEntry := httpapi.NewToken("M-4")
	tokens, err := httpapi.ParseTokens(staffEntry + "," + acmeEntry)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, ln, settings{
			natsURL: brokerSrv.URL,
			brokerOpts: messaging.Options{
				RetryAfter:   20 * time.Millisecond,
				LongestPause: 80 * time.Millisecond,
				Tries:        5,
			},
			tokens:       tokens,
			now:          clk.now,
			log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
			networkURL:   netSrv.URL,
			networkKey:   "test-key",
			networkEvery: 20 * time.Millisecond,
			networkPace:  15 * time.Millisecond,
			networkHTTP:  netSrv.Client(),
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("shutdown: %v", err)
		}
	}()

	baseURL := "http://" + ln.Addr().String()
	staff := newBearerClient(t, baseURL, staffTok)
	acme := newBearerClient(t, baseURL, acmeTok)

	// Wait for network poller to open D-1.
	soon(t, func() error {
		got, err := staff.GetDisputeWithResponse(ctx, "D-1")
		if err != nil || got.JSON200 == nil {
			return fmt.Errorf("D-1 not open yet: %v", err)
		}
		return nil
	})

	// Fail the next POST to fakenet with a 503; the network Router listener must retry and pass it on.
	fake.Next(fakenet.Fail(503, "TMP"))
	clk.set(march1.AddDate(0, 0, 4))
	evRes, err := acme.SendEvidenceWithResponse(ctx, "D-1", api.Evidence{Text: "courier record"})
	if err != nil || evRes.JSON200 == nil {
		t.Fatalf("SendEvidence: %v status=%d", err, evRes.StatusCode())
	}

	soon(t, func() error {
		got := fake.Evidence("88-1042")
		if !slices.Equal(got, []string{"courier record"}) {
			return fmt.Errorf("network evidence = %q; want [courier record]", got)
		}
		return nil
	})
}
