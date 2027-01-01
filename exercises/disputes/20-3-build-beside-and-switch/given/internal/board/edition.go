package board

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrNotReady means that an edition hasn't come as far as the one that is shown. It will
// be ready later.
var ErrNotReady = errors.New("this edition isn't ready")

// Listener is the name under which the broker remembers how far an edition has come. A new
// edition has a new name. The broker doesn't know it, and begins with the first event.
func Listener(edition int) string { return fmt.Sprintf("board-%d", edition) }

// Shown returns the edition that everybody sees, or 0 when there's none yet.
func (b *Board) Shown(ctx context.Context) (edition int, err error) {
	err = b.pool.QueryRow(ctx, `SELECT edition FROM board_shown`).Scan(&edition)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return edition, err
}

// Retire throws an edition away, but never the one that is shown.
func (b *Board) Retire(ctx context.Context, edition int) (rows int64, err error) {
	gone, err := b.pool.Exec(ctx, `
		DELETE FROM board WHERE edition = $1
		AND NOT EXISTS (SELECT FROM board_shown WHERE edition = $1)`, edition)
	return gone.RowsAffected(), err
}
