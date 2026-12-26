package main

import (
	"context"
	"log/slog"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/notify"
)

// letterTimeout is how long a merchant's letter may keep a request waiting.
const letterTimeout = 5 * time.Second

// telling is a store that also tells the merchant. It does so after the change is kept,
// because a letter can't be rolled back.
//
// The price: when this program dies between the two, or the letter fails, the merchant
// never hears of it. Chapter 17 mends that.
type telling struct {
	disputes.Store
	letters *notify.Letters
	log     *slog.Logger
}

func (t telling) Add(ctx context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	kept, err := t.Store.Add(ctx, d)
	if err == nil {
		t.tell(ctx, disputes.Dispute{}, kept)
	}
	return kept, err
}

func (t telling) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	var before disputes.Dispute
	kept, err := t.Store.Update(ctx, caller, id, func(d *disputes.Dispute) error {
		before = *d // the last call counts, when the store needs more than one
		return change(d)
	})
	if err == nil {
		t.tell(ctx, before, kept)
	}
	return kept, err
}

// tell turns a change of a dispute into a letter, when there is one to write.
func (t telling) tell(ctx context.Context, before, after disputes.Dispute) {
	// The change is kept, so the letter goes out even when the caller has hung up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), letterTimeout)
	defer cancel()
	var err error
	switch id, merchant := string(after.ID()), string(after.MerchantID()); {
	case before.ID() == "" || before.Round() != after.Round():
		err = t.letters.RoundOpened(ctx, notify.Round{
			Dispute: id, Merchant: merchant, Number: after.Round(), Amount: after.Amount(), Reason: after.Reason(), AnswerBy: after.EvidenceDueAt(),
		})
	case before.Status() != after.Status() && (after.Status() == disputes.Won || after.Status() == disputes.Lost):
		err = t.letters.Decided(ctx, notify.Outcome{
			Dispute: id, Merchant: merchant, Amount: after.Amount(), Won: after.Status() == disputes.Won,
		})
	}
	if err != nil {
		t.log.Error("a letter is lost", "dispute", after.ID(), "err", err)
	}
}
