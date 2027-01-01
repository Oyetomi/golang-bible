package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/outbox"
)

// runResend is for the day on which the broker has lost its messages. It lets everything
// that left since a moment leave once more. DATABASE_URL says where the outbox is.
//
//	disputesctl resend 2027-05-06T02:00:00Z
//
// Take a moment before the loss, and rather an hour too early than a minute too late:
// what a listener has handled, it skips. Start the programs again afterwards.
func runResend(ctx context.Context, databaseURL, since string, out io.Writer) error {
	if databaseURL == "" {
		return errors.New("DATABASE_URL isn't set: resend works on the outbox itself")
	}
	at, err := parseTime(since)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := outbox.Again(ctx, pool, at)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d messages leave once more. Now start the programs again.\n", n)
	return nil
}
