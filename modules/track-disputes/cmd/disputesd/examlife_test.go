package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"time"

	"meridian/api"
	"meridian/internal/exam"
	"meridian/internal/network/fakenet"
	"meridian/internal/notify"
)

// A mailServer has the mail of all merchants. It isn't ours, so it doesn't die.
type mailServer struct {
	mu      sync.Mutex
	letters []exam.Mail
	closed  bool
}

// close lets the server refuse every letter, or take them again.
func (m *mailServer) close(closed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = closed
}

func (m *mailServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var l notify.Letter
	if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		http.Error(w, "come back later", http.StatusServiceUnavailable)
		return
	}
	m.letters = append(m.letters, exam.Mail{Merchant: l.Merchant, Subject: l.Subject})
}

// A cardNetwork is the fake one of chapter 11, with a clock that can stand still while a
// case is being written. The date in a case has to fit the moment when it was opened.
type cardNetwork struct {
	*fakenet.Network
	paper paper
	mu    sync.Mutex
	still time.Time
}

func newCardNetwork(p paper) *cardNetwork {
	n := &cardNetwork{paper: p}
	n.Network = fakenet.New(n.now)
	return n
}

func (n *cardNetwork) now() time.Time {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.still.IsZero() {
		return n.still
	}
	return n.paper.now()
}

func (n *cardNetwork) setClock(p paper) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.paper = p
}

func (n *cardNetwork) stand(at time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.still = at
}

var networkOffice = time.FixedZone("network time", -5*60*60)

// openCase opens a round. days is how long the network waits for our answer.
func (x *examination) openCase(c fakenet.Case, days int) {
	x.opening.Lock()
	defer x.opening.Unlock()
	at := x.net.paper.now()
	x.net.stand(at)
	defer x.net.stand(time.Time{})
	c.RspBy = at.In(networkOffice).AddDate(0, 0, days).Format("060102")
	x.net.Chargeback(c)
}

// ask sends one request and writes down what the caller knows afterwards. When it's not a
// yes, the caller tries again with the other copy of the program, unless somebody has said
// no, or a second try could do the same thing twice.
func (x *examination) ask(n exam.Note, merchant string, send func(context.Context, *api.ClientWithResponses) (answer, error)) (answer, exam.Answer) {
	for try := 0; ; try++ {
		ctx, cancel := context.WithTimeout(context.Background(), x.paper.real(2*time.Second))
		got, err := send(ctx, x.callers[merchant][try%2])
		cancel()
		status := 0
		if err == nil {
			status = got.StatusCode()
		}
		n.Answer = exam.AnswerOf(status, err)
		x.diary.Add(n)
		switch {
		case n.Answer == exam.Yes, n.Answer == exam.No && err == nil:
			return got, n.Answer
		case n.Answer == exam.Unknown && n.Asked == exam.Open:
			return nil, exam.Unknown // perhaps it's there, and a second try would open another one
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// wait returns when a dispute is as somebody expects it. After ten seconds of a calm
// system, they stop waiting: something is lost, and the check at the end finds out what.
func (x *examination) wait(payment string, ok func(exam.Dispute) bool) (exam.Dispute, bool) {
	for end := x.paper.Began.Add(x.paper.real(x.paper.Calm + 10*time.Second)); time.Now().Before(end) && x.ctx.Err() == nil; {
		if d, there := x.dispute(payment); there && ok(d) {
			return d, true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return exam.Dispute{}, false
}

// days sleeps for so many days of the exam.
func (x *examination) days(n float64) {
	for end := x.paper.now().Add(time.Duration(n * float64(24*time.Hour))); x.paper.now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
}

// life plays one dispute from the first notice to its end. What happens in it was drawn
// before, so the same seed gives the same lives.
func (x *examination) life(i int) {
	draw := rand.New(rand.NewPCG(x.seed, uint64(i)))
	merchant, payment := x.merchants[draw.IntN(len(x.merchants))], fmt.Sprintf("P-%d", 1000+i)
	cents := 100 * (5 + draw.Int64N(200))
	if draw.IntN(4) == 0 {
		x.byHand(draw, merchant, payment, cents)
		return
	}
	c := fakenet.Case{
		Ref: fmt.Sprintf("88-%d", 1000+i), Stage: "1", RsnCd: "31", Ccy: "840",
		TxnAmt: fmt.Sprintf("%012d", cents*10), Acceptor: merchant, AcqRef: payment,
	}
	// The network says it once and waits until we've taken it. So for us that's a yes.
	x.diary.Add(exam.Note{Asked: exam.Open, About: payment, Answer: exam.Yes})
	x.openCase(c, 20)
	d, ok := x.wait(payment, func(exam.Dispute) bool { return true })
	if !ok || !x.round(draw, d, 1, 6.9) {
		return
	}
	x.days(1 + draw.Float64())
	c.Stage = "2"
	x.openCase(c, 6)
	if d, ok = x.wait(payment, func(d exam.Dispute) bool { return d.Round == 2 }); ok {
		x.round(draw, d, 2, 2.9)
	}
}

// round plays one round, in which the merchant has about most days. It reports whether the
// cardholder's bank opens another one.
func (x *examination) round(draw *rand.Rand, d exam.Dispute, round int, most float64) bool {
	what, when := draw.IntN(10), draw.Float64()*most
	won, again := draw.IntN(3) > 0, draw.IntN(3) == 0
	switch {
	case what < 3: // nobody answers, and the chase closes it
		return false
	case what < 4:
		x.days(when)
		x.giveUp(d)
		return false
	}
	x.days(when)
	text := fmt.Sprintf("courier record for %s, round %d", d.Payment, round)
	if !x.answer(d, text) {
		return false // too late
	}
	d, ok := x.wait(d.Payment, func(now exam.Dispute) bool {
		return !now.ClosedAt.IsZero() || slices.Contains(x.net.Evidence(d.Case), text)
	})
	if !ok || !d.ClosedAt.IsZero() {
		return false // we were too late for the network, and it's lost
	}
	x.days(1 + draw.Float64())
	decision := "ISS"
	if won {
		decision = "ACQ"
	}
	x.net.Close(d.Case, fmt.Sprint(round), decision)
	d, ok = x.wait(d.Payment, func(now exam.Dispute) bool { return !now.ClosedAt.IsZero() })
	return ok && round == 1 && d.Status == "won" && again
}

// byHand is a dispute that our staff enter, and that the network never hears of.
func (x *examination) byHand(draw *rand.Rand, merchant, payment string, cents int64) {
	got, a := x.ask(exam.Note{Asked: exam.Open, About: payment}, "staff", func(ctx context.Context, c *api.ClientWithResponses) (answer, error) {
		return c.OpenDisputeWithResponse(ctx, api.NewDispute{MerchantID: merchant, PaymentID: payment, AmountCents: cents, Currency: "USD", Reason: "goods_not_received"})
	})
	if a != exam.Yes {
		return // if it's there all the same, nobody answers, and the chase closes it
	}
	d := exam.Dispute{ID: got.(*api.OpenDisputeResponse).JSON201.ID, Merchant: merchant, Payment: payment}
	if draw.IntN(3) == 0 {
		return
	}
	x.days(draw.Float64() * 6.9)
	if !x.answer(d, "courier record for "+payment) {
		return
	}
	outcome := []string{"won", "lost"}[draw.IntN(2)]
	x.ask(exam.Note{Asked: exam.Outcome, About: d.ID, Text: outcome}, "staff", func(ctx context.Context, c *api.ClientWithResponses) (answer, error) {
		return c.RecordOutcomeWithResponse(ctx, d.ID, api.Outcome{Outcome: outcome})
	})
}

func (x *examination) answer(d exam.Dispute, text string) bool {
	x.ask(exam.Note{Asked: exam.Evidence, About: d.ID, Text: text}, d.Merchant, func(ctx context.Context, c *api.ClientWithResponses) (answer, error) {
		return c.SendEvidenceWithResponse(ctx, d.ID, api.Evidence{Text: text})
	})
	// It may be a no because an earlier try without an answer had worked. So look.
	now, ok := x.wait(d.Payment, func(now exam.Dispute) bool { return now.Evidence == text || !now.ClosedAt.IsZero() })
	return ok && now.Evidence == text
}

func (x *examination) giveUp(d exam.Dispute) {
	x.ask(exam.Note{Asked: exam.GiveUp, About: d.ID}, d.Merchant, func(ctx context.Context, c *api.ClientWithResponses) (answer, error) {
		return c.AcceptDisputeWithResponse(ctx, d.ID)
	})
}
