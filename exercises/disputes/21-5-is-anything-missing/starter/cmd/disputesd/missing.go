package main

import (
	"context"
	"time"

	"meridian/internal/archive"
	"meridian/internal/outbox"
)

// missing compares what was published with what the archive has, for the days that are
// over. It returns a line for each day and kind of event where the two differ.
//
// TODO: the draft compares too much. It calls somebody every night, and nothing is missing.
func (a *archivist) missing(ctx context.Context) ([]string, error) {
	from, to := time.Time{}, a.now()
	published := archive.Counts{}
	if err := outbox.Sent(ctx, a.pool, from, to, published.Add); err != nil {
		return nil, err
	}
	kept, err := archive.New(a.disk.Files(), 2).Count(ctx, from, to)
	if err != nil {
		return nil, err
	}
	return archive.Differ(published, kept), nil
}
