package outbox

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run forwards messages until ctx ends. It looks when the doorbell rings. It also looks
// from time to time when it hasn't, because a bell that rings while the connection is
// broken is lost.
func (f *Forwarder) Run(ctx context.Context) {
	bell := make(chan struct{}, 1) // one ring is enough, however many come
	go f.listen(ctx, bell)
	look := time.NewTicker(f.opts.Every)
	defer look.Stop()
	clean := time.NewTicker(time.Hour)
	defer clean.Stop()
	for ctx.Err() == nil {
		left, err := f.Forward(ctx)
		if err != nil {
			f.opts.Log.Error("outbox: a round failed, and another one follows", "err", err)
		}
		if left > 0 {
			continue // the ones that were behind these can leave now
		}
		select {
		case <-bell:
		case <-look.C:
		case <-clean.C:
			if _, err := Forget(ctx, f.pool, f.opts.Keep); err != nil {
				f.opts.Log.Warn("outbox: old messages stay for now", "err", err)
			}
		case <-ctx.Done():
		}
	}
}

// listen rings bell each time a transaction with a message has committed. When the
// connection breaks, it makes a new one.
func (f *Forwarder) listen(ctx context.Context, bell chan<- struct{}) {
	for ctx.Err() == nil {
		err := f.hear(ctx, bell)
		if ctx.Err() != nil {
			return
		}
		f.opts.Log.Warn("outbox: nobody hears the doorbell for a moment", "err", err)
		select {
		case <-time.After(f.opts.Every):
		case <-ctx.Done():
		}
	}
}

func (f *Forwarder) hear(ctx context.Context, bell chan<- struct{}) error {
	// PostgreSQL rings for the connection that said LISTEN, so this one isn't shared.
	conn, err := pgx.ConnectConfig(ctx, f.pool.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	if _, err := conn.Exec(ctx, `LISTEN outbox`); err != nil {
		return err
	}
	for {
		select {
		case bell <- struct{}{}: // the first time for whatever came before LISTEN
		default: // it has rung already, and nobody has looked yet
		}
		if _, err := conn.WaitForNotification(ctx); err != nil {
			return err
		}
	}
}

// Forget removes messages that left longer ago than age, and returns how many.
func Forget(ctx context.Context, pool *pgxpool.Pool, age time.Duration) (int64, error) {
	gone, err := pool.Exec(ctx, `DELETE FROM outbox WHERE sent_at < now() - $1::interval`, age)
	return gone.RowsAffected(), err
}
