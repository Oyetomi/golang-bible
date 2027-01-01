// Finished measures chapter 16's real Router listeners against a real NATS
// JetStream broker:
//  1. A temporary mail-server outage (2 s down, 50 disputes, 5 runs): late, none lost, 0 dead letters.
//  2. A real permanent failure session (Harbour M-9 missing mail address) -> DEAD -> SendBack.
//  3. Partner rate-limit throttling (messaging.Throttle) vs unthrottled bursts (20 calls, 5 runs).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/failure"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/money"
	"meridian/internal/notify"
	"meridian/measure/brokerd"
)

const (
	outageRuns     = 5
	outageDisputes = 50
	outageDuration = 2 * time.Second
	throttleRuns   = 5
	throttleMsgs   = 20
	partnerEvery   = 50 * time.Millisecond // 20 req/s partner limit
)

var (
	check  = brokerd.Check
	in2027 = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
)

func main() {
	brokerd.Main()
	ctx := context.Background()

	measureOutage(ctx)
	fmt.Println()
	measureD31Session(ctx)
	fmt.Println()
	measureThrottle(ctx)
}

type fakeMail struct {
	mu        sync.Mutex
	down      bool
	noAddress map[string]bool
	sent      []notify.Letter
	calls     int
}

func (m *fakeMail) Send(_ context.Context, l notify.Letter) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.down {
		return errors.New("503 mail server unavailable")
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

func (m *fakeMail) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

func (m *fakeMail) totalCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func (m *fakeMail) setDown(v bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.down = v
}

func (m *fakeMail) setAddress(merchant string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.noAddress == nil {
		m.noAddress = map[string]bool{}
	}
	m.noAddress[merchant] = !ok
}

func notifyHandler(letters *notify.Letters) func(context.Context, contracts.DisputeOpened) error {
	return func(ctx context.Context, e contracts.DisputeOpened) error {
		amt, err := money.New(e.AmountCents, e.Currency)
		if err != nil {
			return messaging.Permanent(fmt.Errorf("mail %s: %w", e.DisputeID, err))
		}
		err = letters.RoundOpened(ctx, notify.Round{
			Dispute: e.DisputeID, Merchant: e.MerchantID, Number: 1,
			Amount: amt, Reason: e.Reason, AnswerBy: e.EvidenceDueAt,
		})
		if err != nil {
			err = fmt.Errorf("mail %s: %w", e.DisputeID, err)
			switch failure.KindOf(err) {
			case failure.KindInvalid, failure.KindForbidden, failure.KindRefused:
				return messaging.Permanent(err)
			}
			return err
		}
		return nil
	}
}

func measureOutage(ctx context.Context) {
	var recoverMS []float64
	var deadTotal, lostTotal int
	for range outageRuns {
		dir, err := os.MkdirTemp("", "ch16-fin-out-")
		check(err)
		brk := brokerd.Start(dir, "")

		silent := slog.New(slog.NewTextHandler(io.Discard, nil))
		client, err := messaging.Connect(ctx, brk.URL, messaging.Options{
			RetryAfter:   200 * time.Millisecond,
			LongestPause: 800 * time.Millisecond,
			Tries:        15,
			Log:          silent,
		})
		check(err)

		mail := &fakeMail{down: true}
		router := messaging.NewRouter(client, silent)
		router.Listen("notify", messaging.On(notifyHandler(notify.New(mail))))
		check(router.Start(ctx))

		svc := disputes.NewService(memstore.New(), func() time.Time { return in2027 })
		staff := disputes.Caller{Staff: true}
		for i := range outageDisputes {
			d, err := svc.Open(ctx, staff, disputes.Details{
				MerchantID: "M-4", PaymentID: disputes.PaymentID(fmt.Sprintf("P-%d", i)),
				AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received",
			})
			check(err)
			m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
				DisputeID: string(d.ID()), MerchantID: string(d.MerchantID()), PaymentID: string(d.PaymentID()),
				AmountCents: d.Amount().Minor(), Currency: d.Amount().Currency(), Reason: d.Reason(), EvidenceDueAt: d.EvidenceDueAt(),
			}, d.OpenedAt())
			check(err)
			check(client.Publish(ctx, m))
		}

		time.Sleep(outageDuration)
		backAt := time.Now()
		mail.setDown(false)

		deadline := time.Now().Add(15 * time.Second)
		for mail.count() < outageDisputes && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		recoverMS = append(recoverMS, float64(time.Since(backAt).Microseconds())/1000.0)
		lostTotal += outageDisputes - mail.count()

		for _, err := range client.Letters(ctx) {
			check(err)
			deadTotal++
		}
		check(router.Stop(ctx))
		brk.Kill()
		_ = os.RemoveAll(dir)
	}
	slices.Sort(recoverMS)
	fmt.Printf("Mail server outage on real notify listener (%d runs, %d disputes, %v down, RetryAfter=200ms Longest=800ms):\n",
		outageRuns, outageDisputes, outageDuration)
	fmt.Printf("  delivered: %d/%d   lost: %d   dead letters: %d\n", outageRuns*outageDisputes-lostTotal, outageRuns*outageDisputes, lostTotal, deadTotal)
	fmt.Printf("  last mail after recovery: median %.0f ms (range %.0f–%.0f ms)\n",
		recoverMS[len(recoverMS)/2], recoverMS[0], recoverMS[len(recoverMS)-1])
}

func measureD31Session(ctx context.Context) {
	dir, err := os.MkdirTemp("", "ch16-fin-d31-")
	check(err)
	defer os.RemoveAll(dir)
	brk := brokerd.Start(dir, "")
	defer brk.Kill()

	silent := slog.New(slog.NewTextHandler(io.Discard, nil))
	client, err := messaging.Connect(ctx, brk.URL, messaging.Options{
		RetryAfter: 100 * time.Millisecond, LongestPause: 500 * time.Millisecond, Tries: 5, Log: silent,
	})
	check(err)

	mail := &fakeMail{noAddress: map[string]bool{"M-9": true}}
	router := messaging.NewRouter(client, silent)
	router.Listen("notify", messaging.On(notifyHandler(notify.New(mail))))
	check(router.Start(ctx))

	publish := func(id, merchant string, minor int64, ccy string) {
		m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
			DisputeID: id, MerchantID: merchant, PaymentID: "P-9", AmountCents: minor, Currency: ccy,
			Reason: "goods_not_received", EvidenceDueAt: in2027.AddDate(0, 0, 7),
		}, in2027)
		check(err)
		check(client.Publish(ctx, m))
	}
	publish("D-31", "M-9", 6400, "JPY")
	publish("D-32", "M-4", 4250, "USD")

	var letter messaging.Letter
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mail.count() == 1 {
			for l, err := range client.Letters(ctx) {
				check(err)
				letter = l
				break
			}
			if letter.Number != 0 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	fmt.Println("Finished-program D-31 session (Harbour M-9 has no mail address on file):")
	fmt.Printf("  D-32 mailed immediately: %d letter(s) sent (merchant %s, subject %q)\n", mail.count(), mail.sent[0].Merchant, mail.sent[0].Subject)
	fmt.Printf("  DEAD letter %d: listener=%s class=%s tries=%d reason=%q\n", letter.Number, letter.Listener, letter.Class, letter.Tries, letter.Reason)

	mail.setAddress("M-9", true)
	check(client.SendBack(ctx, letter.Number))
	deadline = time.Now().Add(5 * time.Second)
	for mail.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	left := 0
	for _, err := range client.Letters(ctx) {
		check(err)
		left++
	}
	fmt.Printf("  After adding M-9's address and SendBack(%d): %d letters sent (second: %s %q), DEAD left=%d\n",
		letter.Number, mail.count(), mail.sent[1].Merchant, mail.sent[1].Subject, left)
	check(router.Stop(ctx))
}

func measureThrottle(ctx context.Context) {
	runMode := func(pace time.Duration) (ms []float64, maxPerSec []int) {
		for range throttleRuns {
			dir, err := os.MkdirTemp("", "ch16-fin-thr-")
			check(err)
			brk := brokerd.Start(dir, "")
			silent := slog.New(slog.NewTextHandler(io.Discard, nil))
			client, err := messaging.Connect(ctx, brk.URL, messaging.Options{Log: silent})
			check(err)

			var mu sync.Mutex
			var stamps []time.Time
			var done atomic.Int64
			paced := messaging.Throttle(pace)(func(_ context.Context, _ messaging.Message) error {
				mu.Lock()
				stamps = append(stamps, time.Now())
				mu.Unlock()
				done.Add(1)
				return nil
			})
			router := messaging.NewRouter(client, silent)
			router.Listen("network", messaging.Do(func(hctx context.Context, c contracts.PassEvidenceOn) error {
				return paced(hctx, messaging.Message{Data: []byte(c.DisputeID)})
			}))
			check(router.Start(ctx))

			start := time.Now()
			for i := range throttleMsgs {
				m, err := messaging.NewCommand(ctx, contracts.PassEvidenceOn{DisputeID: fmt.Sprintf("D-%d", i+1)}, in2027)
				check(err)
				check(client.Publish(ctx, m))
			}
			deadline := time.Now().Add(10 * time.Second)
			for done.Load() < throttleMsgs && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			ms = append(ms, float64(time.Since(start).Microseconds())/1000.0)
			// Peak calls inside any 100 ms window * 10 = peak rate/sec (for 20 msgs at 50 ms, <= 2 calls / 100 ms).
			peak := 0
			for i, t0 := range stamps {
				cnt := 0
				for j := i; j < len(stamps) && stamps[j].Sub(t0) < 100*time.Millisecond; j++ {
					cnt++
				}
				if cnt > peak {
					peak = cnt
				}
			}
			maxPerSec = append(maxPerSec, peak)
			check(router.Stop(ctx))
			brk.Kill()
			_ = os.RemoveAll(dir)
		}
		slices.Sort(ms)
		slices.Sort(maxPerSec)
		return ms, maxPerSec
	}

	burstMS, burstPeak := runMode(0)
	pacedMS, pacedPeak := runMode(partnerEvery)
	fmt.Printf("Partner rate limiting (%d PassEvidenceOn commands, %d runs, partner limit 1 call per %v):\n", throttleMsgs, throttleRuns, partnerEvery)
	fmt.Printf("  unthrottled:             median %6.1f ms (range %.1f–%.1f ms), peak %d calls in 100 ms\n",
		burstMS[len(burstMS)/2], burstMS[0], burstMS[len(burstMS)-1], burstPeak[len(burstPeak)/2])
	fmt.Printf("  Throttle(%v):           median %6.1f ms (range %.1f–%.1f ms), peak %d calls in 100 ms\n",
		partnerEvery, pacedMS[len(pacedMS)/2], pacedMS[0], pacedMS[len(pacedMS)-1], pacedPeak[len(pacedPeak)/2])
}
