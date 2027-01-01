package sourced

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// EvidenceWindow is how long a merchant has in the first round.
const EvidenceWindow = 7 * 24 * time.Hour

// A Command is something that somebody wants. It can be refused.
type Command interface{ command() }

type (
	OpenDispute struct {
		Merchant disputes.MerchantID
		Payment  disputes.PaymentID
		Amount   money.Money
		Reason   string
	}
	SendEvidence    struct{ Text string }
	AcceptDispute   struct{}
	RecordOutcome   struct{ Won bool }
	ExpireDispute   struct{}
	OpenSecondRound struct{ EvidenceDueAt time.Time }
	GiveEarlyCredit struct{ Amount money.Money }
)

func (OpenDispute) command()     {}
func (SendEvidence) command()    {}
func (AcceptDispute) command()   {}
func (RecordOutcome) command()   {}
func (ExpireDispute) command()   {}
func (OpenSecondRound) command() {}
func (GiveEarlyCredit) command() {}

// The reasons to refuse a command.
var (
	ErrNotFound    = errors.New("there is no dispute with this id")
	ErrInvalid     = errors.New("a detail is missing or wrong")
	ErrTooLate     = errors.New("the time to send evidence is over")
	ErrAlreadySent = errors.New("evidence was already sent in this round")
	ErrTooMuch     = errors.New("early credits can't add up to more than the disputed amount")
	ErrNotNow      = errors.New("the dispute doesn't allow this now")
)

// Decide says what happens when somebody wants c. The answer is a list of events,
// which is empty when nothing has to happen, or the reason why it's refused.
// Decide changes nothing. Whoever calls it has to keep the events.
func Decide(d Dispute, c Command, now time.Time) ([]Event, error) {
	if c, ok := c.(OpenDispute); ok {
		return open(d, c, now)
	}
	if d.Version == 0 {
		return nil, ErrNotFound
	}
	notNow := fmt.Errorf("%w: it is %s in round %d", ErrNotNow, d.Status, d.Round)

	switch c := c.(type) {
	case SendEvidence:
		switch {
		case d.Status == StatusEvidenceSent: // first, so that nobody hears "too late" about evidence that arrived
			return nil, ErrAlreadySent
		case d.Status != StatusNeedsEvidence:
			return nil, notNow
		case !now.Before(d.EvidenceDueAt):
			return nil, ErrTooLate
		case strings.TrimSpace(c.Text) == "":
			return nil, ErrInvalid
		}
		return []Event{EvidenceSent{Text: c.Text}}, nil

	case AcceptDispute:
		if d.Status != StatusNeedsEvidence {
			return nil, notNow
		}
		return []Event{DisputeAccepted{}}, nil

	case RecordOutcome:
		if d.Status != StatusEvidenceSent {
			return nil, notNow
		}
		if c.Won {
			return []Event{DisputeWon{}}, nil
		}
		return []Event{DisputeLost{}}, nil

	case ExpireDispute:
		if d.Status != StatusNeedsEvidence {
			return nil, nil // the clock rang, and there's nothing left to do
		}
		if now.Before(d.EvidenceDueAt) {
			return nil, notNow
		}
		return []Event{DisputeExpired{}}, nil

	case OpenSecondRound:
		if d.Status != StatusWon || d.Round != 1 {
			return nil, notNow
		}
		if !c.EvidenceDueAt.After(now) {
			return nil, ErrInvalid
		}
		return []Event{SecondRoundOpened{EvidenceDueAt: c.EvidenceDueAt.UTC()}}, nil

	case GiveEarlyCredit:
		switch {
		case d.Status != StatusNeedsEvidence && d.Status != StatusEvidenceSent:
			return nil, notNow
		case c.Amount.Minor() <= 0 || c.Amount.Currency() != d.Amount.Currency():
			return nil, ErrInvalid
		case c.Amount.Minor() > d.Amount.Minor()-d.Credited:
			return nil, ErrTooMuch
		}
		return []Event{EarlyCreditGiven{Amount: c.Amount}}, nil
	}
	return nil, fmt.Errorf("no rule for the command %T", c)
}

func open(d Dispute, c OpenDispute, now time.Time) ([]Event, error) {
	if d.Version > 0 {
		return nil, fmt.Errorf("%w: it was opened before", ErrNotNow)
	}
	for _, detail := range []string{string(c.Merchant), string(c.Payment), c.Reason, c.Amount.Currency()} {
		if strings.TrimSpace(detail) == "" {
			return nil, ErrInvalid
		}
	}
	if c.Amount.Minor() <= 0 {
		return nil, ErrInvalid
	}
	return []Event{DisputeOpened{
		Merchant:      c.Merchant,
		Payment:       c.Payment,
		Amount:        c.Amount,
		Reason:        c.Reason,
		EvidenceDueAt: now.UTC().Add(EvidenceWindow),
	}}, nil
}
