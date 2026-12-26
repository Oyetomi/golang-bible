package network

import "context"

// A Layer stands between the card network and our disputes. The network's words go
// in at one side, and News comes out at the other.
type Layer struct {
	client  *Client
	hear    func(context.Context, News) error
	records Records // what PassOn has to remember
}

// NewLayer returns a layer that hands each piece of news to hear. The same news can
// come twice, so hear has to cope with that. When hear returns an error, the notice
// stays in the network's mailbox and comes again.
func NewLayer(client *Client, hear func(context.Context, News) error, records Records) *Layer {
	return &Layer{client: client, hear: hear, records: records}
}

// Left is a notice that Collect couldn't deal with. It's still in the mailbox.
type Left struct {
	Notice
	Err error // why: a *TranslationError, or what hear said
}

// Collect goes through the mailbox once. A notice that is dealt with leaves the
// mailbox. One that isn't stays there, and doesn't stop the ones behind it. The
// error is about the network itself, when it can't be reached.
func (l *Layer) Collect(ctx context.Context) ([]Left, error) {
	notices, err := l.client.Notices(ctx)
	if err != nil {
		return nil, err
	}
	var left []Left
	for _, n := range notices {
		news, err := Read(n.Raw)
		if err == nil {
			err = l.hear(ctx, news)
		}
		if err != nil {
			left = append(left, Left{Notice: n, Err: err})
			continue
		}
		// Only now. A notice that we acknowledge first is lost if we stop in between.
		if err := l.client.Ack(ctx, n.ID); err != nil {
			return left, err
		}
	}
	return left, nil
}
