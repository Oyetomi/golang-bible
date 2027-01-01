package messaging

import "context"

// Done returns a number in the stream of events. Up to there, the listener is finished with
// everything that it wants: it's handled, or put aside. The number only grows.
//
// A listener that never subscribed is an error.
func (b *Broker) Done(ctx context.Context, listener string) (upTo uint64, err error) {
	stream, err := b.js.Stream(ctx, "EVENTS") // this also asks for its last number
	if err != nil {
		return 0, err
	}
	consumer, err := stream.Consumer(ctx, listener)
	if err != nil {
		return 0, err
	}
	info, err := consumer.Info(ctx)
	if err != nil {
		return 0, err
	}
	if info.NumPending == 0 && info.NumAckPending == 0 {
		// Nothing waits. So everything is done that was there when we asked the stream.
		return max(stream.CachedInfo().State.LastSeq, info.AckFloor.Stream), nil
	}
	return info.AckFloor.Stream, nil
}
