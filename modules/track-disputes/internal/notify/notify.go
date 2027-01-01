// Package notify tells merchants what happens to their disputes.
//
// Whoever calls it says what happened. Which words a merchant gets to read is decided in
// here. It knows nothing about disputes but what stands in a letter.
package notify

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"meridian/internal/money"
)

// A Sender brings a letter to a merchant. This package needs one, and doesn't care how it
// works: by mail, on a page, or on paper.
type Sender interface {
	Send(ctx context.Context, l Letter) error
}

// A Letter is ready to be read.
type Letter struct {
	Merchant string // such as M-4; how to reach them is the sender's business
	Subject  string
	Text     string
}

// A Round is what a letter says about a round that has opened.
type Round struct {
	Dispute  string
	Merchant string
	Number   int
	Amount   money.Money
	Reason   string
	AnswerBy time.Time // evidence counts before this moment
}

// An Outcome is what a letter says about the end of a round.
type Outcome struct {
	Dispute  string
	Merchant string
	Amount   money.Money
	Won      bool // seen from the merchant's side
}

// Letters writes to merchants.
type Letters struct{ sender Sender }

// New returns Letters that go out through sender.
func New(sender Sender) *Letters { return &Letters{sender} }

// RoundOpened asks a merchant for evidence.
func (l *Letters) RoundOpened(ctx context.Context, r Round) error {
	by := r.AnswerBy.UTC().Format("Monday, 2 January 2006, 15:04 UTC")
	text := fmt.Sprintf("A cardholder says that a payment was wrong (%s). We're holding %v of your balance until this is decided. Send us your evidence before %s.", r.Reason, r.Amount, by)
	if r.Number > 1 {
		text = "The other side doesn't accept your evidence. " + text
	}
	return l.sender.Send(ctx, Letter{Merchant: r.Merchant, Subject: fmt.Sprintf("Dispute %s: answer before %s", r.Dispute, by), Text: text})
}

// Reminder asks a merchant for evidence once more, shortly before the end.
func (l *Letters) Reminder(ctx context.Context, r Round) error {
	by := r.AnswerBy.UTC().Format("Monday, 2 January 2006, 15:04 UTC")
	return l.sender.Send(ctx, Letter{
		Merchant: r.Merchant, Subject: fmt.Sprintf("Dispute %s: we still need your answer before %s", r.Dispute, by),
		Text: fmt.Sprintf("We haven't heard from you about the %v (%s). Without your evidence, the cardholder keeps the money.", r.Amount, r.Reason),
	})
}

// Expired tells a merchant that the time to answer is over.
func (l *Letters) Expired(ctx context.Context, o Outcome) error {
	return l.sender.Send(ctx, Letter{
		Merchant: o.Merchant, Subject: "Dispute " + o.Dispute + ": closed without your answer",
		Text: fmt.Sprintf("The time to send evidence is over, so the cardholder keeps the %v. There's nothing left to do.", o.Amount),
	})
}

// Decided tells a merchant how it ended.
func (l *Letters) Decided(ctx context.Context, o Outcome) error {
	letter := Letter{Merchant: o.Merchant, Subject: "Dispute " + o.Dispute + ": lost", Text: fmt.Sprintf("The cardholder keeps the %v. There's nothing left to do.", o.Amount)}
	if o.Won {
		letter.Subject = "Dispute " + o.Dispute + ": won"
		letter.Text = fmt.Sprintf("You keep the %v, and we've ended the hold.", o.Amount)
	}
	return l.sender.Send(ctx, letter)
}

// Log is a Sender that only writes down what it would send. It's what we have until
// somebody has chosen a mail service.
type Log struct{ To *slog.Logger }

// Send implements Sender.
func (l Log) Send(ctx context.Context, letter Letter) error {
	l.To.InfoContext(ctx, "a letter that nobody sends yet", "merchant", letter.Merchant, "subject", letter.Subject)
	return nil
}
