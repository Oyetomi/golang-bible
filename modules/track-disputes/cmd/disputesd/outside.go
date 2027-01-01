package main

import (
	"context"

	"meridian/internal/messaging"
)

// tellOutside publishes one public event in all the forms that somebody still reads. It's
// called while one of our own messages is being handled.
//
// After an error, that message comes again, and so do all the forms.
func tellOutside(ctx context.Context, pub messaging.Publisher, forms ...messaging.Event) error {
	for _, e := range forms {
		// When it happened, and not when we got around to telling it.
		m, err := messaging.NewEvent(ctx, e, messaging.MessageTime(ctx))
		if err != nil {
			return err
		}
		// Our own message can come twice. Then the outside gets the same ID again, and can
		// tell that it's a repeat.
		m.ID = messaging.MessageID(ctx) + "/" + e.EventName()
		if err := pub.Publish(ctx, m); err != nil {
			return err
		}
	}
	return nil
}
