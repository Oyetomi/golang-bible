package messaging

import (
	"context"
	"fmt"

	"github.com/nats-io/nats.go/jetstream"
)

// SubscribeInOrder starts a listener that gets the messages about one thing in the order
// of the stream, and the next one only when this one is finished. That holds for all
// copies of the program together, and also when a message fails and comes again.
//
// Messages in other partitions don't wait, so handle is called for several disputes at
// the same time.
func (b *Broker) SubscribeInOrder(ctx context.Context, name string, subjects []string, handle Handler) error {
	stream, err := b.streamOf(ctx, name, subjects)
	if err != nil {
		return err
	}
	for number := range Partitions {
		if err := b.take(ctx, stream, name, jetstream.ConsumerConfig{
			Durable:        fmt.Sprintf("%s-p%d", name, number),
			FilterSubjects: inLine(stream, name, subjects, number),
			// The broker hands out one message, to whichever copy of the program asks
			// first, and gives the next one only after an answer. While a message
			// pauses after a failure, the broker still waits for that answer.
			MaxAckPending: 1,
		}, handle); err != nil {
			return err
		}
	}
	return nil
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
