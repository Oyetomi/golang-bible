package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/archive"
	"meridian/internal/board"
	"meridian/internal/messaging"
)

// batchSize is how many events share a file when many arrive at once.
const batchSize = 100

// An archivist keeps every event in a folder, and looks each night whether one is missing.
type archivist struct {
	dir          string
	disk         *archive.Folder
	broker       *messaging.Broker // one of its own, so that it can stop last
	pool         *pgxpool.Pool     // for the outbox, which knows what was published
	now          func() time.Time
	log          *slog.Logger
	missingLines atomic.Int64 // count of mismatch lines from the most recent nightly check
}

// openArchive begins to keep all events in this folder. The first time, the broker hands
// out everything that it still has.
func openArchive(ctx context.Context, s settings, pool *pgxpool.Pool, onKept func(time.Duration)) (*archivist, error) {
	disk, err := archive.OpenFolder(s.archiveDir)
	if err != nil {
		return nil, fmt.Errorf("the archive's folder: %w", err)
	}
	opts := s.brokerOpts
	opts.Log = cmp.Or(opts.Log, s.log)
	opts.TracerProvider = s.traces
	broker, err := messaging.Connect(ctx, s.natsURL, opts)
	if err != nil {
		_ = disk.Close()
		return nil, err
	}
	a := &archivist{dir: s.archiveDir, disk: disk, broker: broker, pool: pool, now: s.now, log: s.log}
	writer := archive.NewWriter(disk, batchSize, s.archivePause, s.now)
	writer.OnKept = onKept
	if err := archive.Listen(ctx, broker, writer); err != nil {
		a.close()
		return nil, err
	}
	return a, nil
}

// close lets the events in hand reach the disk, and then the folder go. With a pause of a
// second, that takes up to ten seconds.
func (a *archivist) close() {
	a.broker.Close()
	_ = a.disk.Close()
}

// nights calls night at one o'clock UTC, when yesterday is surely over. A night that this
// program misses is no harm, because the next one looks at the same days again.
func (a *archivist) nights(ctx context.Context, every time.Duration) {
	look := time.NewTicker(every)
	defer look.Stop()
	last := a.lastNight()
	for {
		if today := a.lastNight(); today != last {
			if err := a.night(ctx); err != nil {
				a.log.Warn("the archive's night is tried again", "err", err)
			} else {
				last = today
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
	}
}

// lastNight names the night that began last.
func (a *archivist) lastNight() string { return a.now().UTC().Add(-time.Hour).Format(time.DateOnly) }

// night compares, and then makes one file out of the many of each day. A day with a hole
// is merged, too: what's missing gets a file of its own when it comes.
func (a *archivist) night(ctx context.Context) error {
	missing, err := a.missing(ctx)
	if err != nil {
		return err
	}
	a.missingLines.Store(int64(len(missing)))
	for _, line := range missing {
		a.log.Error("the archive and the outbox don't agree", "day", line)
	}
	return archive.Merge(ctx, a.disk, a.now())
}

// fill tells one edition of the board everything that was ever kept, slowly enough that
// today's work goes on beside it. Its listener hears the new events at the same time, and
// many twice. The board doesn't mind.
func (a *archivist) fill(ctx context.Context, b *board.Board, edition int) error {
	all := archive.New(a.disk.Files(), 4).Read(ctx, time.Time{}, a.now())
	n, err := archive.Replay(ctx, all, 2000, messaging.Together(boardRoutes(b, edition)...))
	if err == nil && n > 0 {
		a.log.Info("a new board has the old events", "edition", edition, "events", n)
	}
	return err
}
