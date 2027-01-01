package main

import (
	"context"
	"time"

	"meridian/internal/messaging"
)

// tellOutside publishes one public event in all the forms that somebody still reads. It's
// called while one of our own messages is being handled.
//
// After an error, that message comes again, and so do all the forms.
func tellOutside(ctx context.Context, pub messaging.Publisher, forms ...messaging.Event) error {
	for _, e := range forms {
		// The draft makes a new message each time, and hopes that it arrives.
		m, err := messaging.NewEvent(ctx, e, time.Now())
		if err != nil {
			return err
		}
		_ = pub.Publish(ctx, m)
	}
	return nil
}
