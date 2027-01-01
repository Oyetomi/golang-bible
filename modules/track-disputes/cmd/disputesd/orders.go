package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/chase"
	"meridian/internal/disputes"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
)

// giveOrder turns what the chase wants into a command for the part that can do it. It
// writes the command into the outbox with tx. So the order leaves if the chase's new
// state is kept, and only then.
func giveOrder(now func() time.Time) chase.Give {
	return func(ctx context.Context, tx pgx.Tx, c chase.Chase, o chase.Order) error {
		var command messaging.Command
		switch o {
		case chase.Remind:
			command = contracts.RemindMerchant{DisputeID: c.Dispute, Round: c.Number}
		case chase.Expire:
			command = contracts.CloseRound{DisputeID: c.Dispute, Round: c.Number}
		case chase.PassOn:
			command = contracts.PassEvidenceOn{DisputeID: c.Dispute}
		case chase.Alarm:
			command = contracts.TellStaff{DisputeID: c.Dispute, Round: c.Number}
		default:
			// Better no new state than a state that waits for something nobody was asked for.
			return fmt.Errorf("nobody carries out the order %q", o)
		}
		m, err := messaging.NewCommand(ctx, command, now())
		if err != nil {
			return err
		}
		return outbox.Write(ctx, tx, c.Dispute, m)
	}
}

// closeRound asks the disputes to close a round whose time has run out, and decides what
// their answer means for the message.
func closeRound(ctx context.Context, service *disputes.Service, c contracts.CloseRound) error {
	_, err := service.Expire(ctx, disputes.ID(c.DisputeID), c.Round)
	if errors.Is(err, disputes.ErrNotDueYet) {
		return err // another copy's clock is a little ahead of ours, so try again
	}
	if refused, ok := errors.AsType[*disputes.Error](err); ok && refused.Kind == disputes.KindRefused {
		return nil // answered, given up or closed in the meantime, and the news of that is on its way
	}
	return err
}
