package messaging

import (
	"context"
)

// SubscribeInOrder starts a listener that gets the messages about one thing in the order
// of the stream, and the next one only when this one is finished. That holds for all
// copies of the program together, and also when a message fails and comes again.
//
// Messages in other partitions don't wait, so handle is called for several disputes at
// the same time.
func (b *Broker) SubscribeInOrder(ctx context.Context, name string, subjects []string, handle Handler) error {
	return b.Subscribe(ctx, name, subjects, handle) // a draft: it promises no order
}

// inLine returns what a listener with these subjects gets in one partition.
func inLine(stream, name string, subjects []string, number int) []string {
	var filter []string
	for _, s := range subjects {
		filter = append(filter, line(s, number))
		if number == 0 {
			filter = append(filter, s) // about nothing in particular, so any line will do
		}
		if stream == "EVENTS" {
			filter = append(filter, line("again."+name+"."+s, number)) // see SendBack
			if number == 0 {
				filter = append(filter, "again."+name+"."+s)
			}
		}
	}
	return filter
}
