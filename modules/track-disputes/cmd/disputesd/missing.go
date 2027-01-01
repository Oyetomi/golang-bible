package main

import (
	"context"
	"strings"
	"time"

	"meridian/internal/archive"
	"meridian/internal/outbox"
)

// missing compares what was published with what the archive has, for the days that are
// over. It returns a line for each day and kind of event where the two differ.
//
// The outbox remembers a week, so the oldest of its days may be there only in part. And
// what we say to the outside goes past the outbox, so it can't be compared.
func (a *archivist) missing(ctx context.Context) ([]string, error) {
	today := a.now().UTC().Truncate(24 * time.Hour)
	from := today.AddDate(0, 0, -6)
	published := archive.Counts{}
	if err := outbox.Sent(ctx, a.pool, from, today, published.Add); err != nil {
		return nil, err
	}
	kept, err := archive.New(a.disk.Files(), 2).Count(ctx, from, today)
	if err != nil {
		return nil, err
	}
	for _, subjects := range kept {
		for subject := range subjects {
			if strings.HasPrefix(subject, "event.public.") {
				delete(subjects, subject)
			}
		}
	}
	return archive.Differ(published, kept), nil
}
