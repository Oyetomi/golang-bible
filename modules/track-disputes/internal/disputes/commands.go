package disputes

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"meridian/internal/disputes/cqrs"
)

// Commands ask Meridian to change a dispute. Each command has one handler that
// checks the rules and may refuse.

type OpenDisputeCmd struct {
	Caller  Caller
	Details Details
}

type SendEvidenceCmd struct {
	Caller Caller
	ID     ID
	Text   string
}

type AcceptDisputeCmd struct {
	Caller Caller
	ID     ID
}

type RecordOutcomeCmd struct {
	Caller  Caller
	ID      ID
	Outcome string
}

type WithdrawDisputeCmd struct {
	Caller Caller
	ID     ID
}

type OpenSecondRoundCmd struct {
	Caller   Caller
	ID       ID
	OpenedAt time.Time
}

type GiveEarlyCreditCmd struct {
	Caller      Caller
	ID          ID
	Credit      CreditDetails
	SeenVersion *int64
}

// Queries ask for data without changing any dispute.

type GetDisputeQuery struct {
	Caller Caller
	ID     ID
}

// AppOptions configures the decorators and read models for App.
type AppOptions struct {
	Log        *slog.Logger
	Observe    func(name string, took time.Duration, err error)
	RetryTries int           // <= 1 disables automatic retries on commands
	RetryPause time.Duration // pause between transient retries
	Worklist   WorklistReader
}

// App groups every dispute command and query as typed CQRS handlers wrapped with
// logging, metrics and selective retry decorators. A decorator around the service
// sees none of pgstore's transaction hooks.
type App struct {
	Open            cqrs.Handler[OpenDisputeCmd, Dispute]
	SendEvidence    cqrs.Handler[SendEvidenceCmd, Dispute]
	Accept          cqrs.Handler[AcceptDisputeCmd, Dispute]
	RecordOutcome   cqrs.Handler[RecordOutcomeCmd, Dispute]
	Withdraw        cqrs.Handler[WithdrawDisputeCmd, Dispute]
	OpenSecondRound cqrs.Handler[OpenSecondRoundCmd, Dispute]
	GiveEarlyCredit cqrs.Handler[GiveEarlyCreditCmd, Dispute]

	Get      cqrs.Handler[GetDisputeQuery, Dispute]
	Worklist cqrs.Handler[GetWorklistQuery, WorklistPage]
}

// NewApp wires a Service and WorklistReader into decorated command and query handlers.
func NewApp(svc *Service, opts AppOptions) *App {
	reader := opts.Worklist
	if reader == nil && svc != nil {
		if r, ok := svc.store.(WorklistReader); ok {
			reader = r
		}
	}
	return &App{
		Open: wrapCmd("disputes.open", opts, func(ctx context.Context, c OpenDisputeCmd) (Dispute, error) {
			return svc.Open(ctx, c.Caller, c.Details)
		}),
		SendEvidence: wrapCmd("disputes.send_evidence", opts, func(ctx context.Context, c SendEvidenceCmd) (Dispute, error) {
			return svc.SendEvidence(ctx, c.Caller, c.ID, c.Text)
		}),
		Accept: wrapCmd("disputes.accept", opts, func(ctx context.Context, c AcceptDisputeCmd) (Dispute, error) {
			return svc.Accept(ctx, c.Caller, c.ID)
		}),
		RecordOutcome: wrapCmd("disputes.record_outcome", opts, func(ctx context.Context, c RecordOutcomeCmd) (Dispute, error) {
			return svc.RecordOutcome(ctx, c.Caller, c.ID, c.Outcome)
		}),
		Withdraw: wrapCmd("disputes.withdraw", opts, func(ctx context.Context, c WithdrawDisputeCmd) (Dispute, error) {
			return svc.Withdraw(ctx, c.Caller, c.ID)
		}),
		OpenSecondRound: wrapCmd("disputes.open_second_round", opts, func(ctx context.Context, c OpenSecondRoundCmd) (Dispute, error) {
			return svc.OpenSecondRound(ctx, c.Caller, c.ID, c.OpenedAt)
		}),
		GiveEarlyCredit: wrapCmd("disputes.give_early_credit", opts, func(ctx context.Context, c GiveEarlyCreditCmd) (Dispute, error) {
			return svc.GiveEarlyCredit(ctx, c.Caller, c.ID, c.Credit, c.SeenVersion)
		}),
		Get: wrapQuery("disputes.get", opts, func(ctx context.Context, q GetDisputeQuery) (Dispute, error) {
			return svc.Get(ctx, q.Caller, q.ID)
		}),
		Worklist: wrapQuery("disputes.worklist", opts, func(ctx context.Context, q GetWorklistQuery) (WorklistPage, error) {
			if reader == nil {
				return WorklistPage{}, errors.New("no worklist reader configured")
			}
			return reader.ListWorklist(ctx, q)
		}),
	}
}

func wrapCmd[In, Out any](name string, opts AppOptions, fn func(context.Context, In) (Out, error)) cqrs.Handler[In, Out] {
	return cqrs.Chain(
		cqrs.HandlerFunc[In, Out](fn),
		cqrs.Logging[In, Out](opts.Log, name),
		cqrs.Metrics[In, Out](name, opts.Observe),
		cqrs.Retry[In, Out](opts.RetryTries, opts.RetryPause, IsRetryable),
	)
}

func wrapQuery[In, Out any](name string, opts AppOptions, fn func(context.Context, In) (Out, error)) cqrs.Handler[In, Out] {
	return cqrs.Chain(
		cqrs.HandlerFunc[In, Out](fn),
		cqrs.Logging[In, Out](opts.Log, name),
		cqrs.Metrics[In, Out](name, opts.Observe),
	)
}
