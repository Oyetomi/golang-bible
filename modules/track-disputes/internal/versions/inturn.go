package versions

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrEarly means that an event before this one is missing. It may still come, so for a
// listener this is a temporary failure.
var ErrEarly = errors.New("an earlier event is missing")

// InTurn is for a listener that needs all events about a thing, each right after the one
// before it. It notes a version, and returns true, when it's the next one. It returns
// false for a repeat, and the listener has nothing to do.
//
// When an earlier one is missing, nothing is noted and the error is ErrEarly. A listener
// returns it, and the broker brings the event again after a pause. Like Newer, InTurn
// uses the caller's transaction, and a second copy of the listener waits for the first.
//
// It's not for a listener that hears only some of the events, because then there are
// always gaps. And one that was started with SubscribeInOrder can't wait for an event
// that stands behind this one in the same line.
func InTurn(ctx context.Context, tx pgx.Tx, listener, about string, version int64) (bool, error) {
	// There has to be a row before we can lock it. No event has version 0.
	if _, err := tx.Exec(ctx, `
		INSERT INTO versions (listener, about, version) VALUES ($1, $2, 0)
		ON CONFLICT DO NOTHING`, listener, about); err != nil {
		return false, err
	}
	var known int64
	if err := tx.QueryRow(ctx, `
		SELECT version FROM versions WHERE listener = $1 AND about = $2
		FOR UPDATE`, listener, about).Scan(&known); err != nil {
		return false, err
	}
	switch {
	case version <= known:
		return false, nil
	case version > known+1:
		return false, fmt.Errorf("%s has version %d of %s, and now %d has come: %w", listener, known, about, version, ErrEarly)
	}
	_, err := tx.Exec(ctx, `
		UPDATE versions SET version = $3
		WHERE listener = $1 AND about = $2`, listener, about, version)
	return err == nil, err
}
