package messaging

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// A Letter is a message that a listener couldn't handle, and what we know about it.
// It lies in the stream DEAD until somebody has dealt with it.
type Letter struct {
	Number   uint64      // its place in DEAD, and its name for SendBack
	Listener string      // who couldn't handle it
	Subject  string      // the message's own subject
	About    string      // what the message is about, such as "D-17"
	Header   nats.Header // everything that the message came with
	Data     []byte
	Class    Class
	Reason   string
	Tries    int       // how often the listener was given it
	Returns  int       // how often it was sent back before
	PutAside time.Time // when it came here
}

// The headers that a letter has on top of the message's own.
const (
	idHeader      = "Meridian-Id" // the message's ID, when Nats-Msg-Id is another
	classHeader   = "Meridian-Dead-Class"
	reasonHeader  = "Meridian-Dead-Reason"
	triesHeader   = "Meridian-Dead-Tries"
	returnsHeader = "Meridian-Returns"
)

// toLetter copies msg for the stream DEAD, also when nobody can read it.
func toLetter(listener string, msg jetstream.Msg, tries int, cause error) *nats.Msg {
	place := listener
	if md, err := msg.Metadata(); err == nil {
		place = fmt.Sprintf("%s-%s-%d", listener, md.Stream, md.Sequence.Stream)
	}
	letter := nats.NewMsg("dead." + listener + "." + ownSubject(msg.Subject()))
	letter.Data = msg.Data()
	letter.Header = ownHeader(msg.Headers())
	// The same message can be put aside twice, when our answer to the broker gets lost.
	letter.Header.Set(jetstream.MsgIDHeader, place)
	letter.Header.Set(classHeader, string(ClassOf(cause)))
	letter.Header.Set(reasonHeader, short(cause.Error()))
	letter.Header.Set(triesHeader, strconv.Itoa(tries))
	return letter
}

// ownHeader returns a copy of what the message came with. Headers that begin with
// "Nats-" are orders to the broker, such as "only for the stream EVENTS", and would
// get a copy refused. The message's ID is in one of them, so it moves.
func ownHeader(h nats.Header) nats.Header {
	own := nats.Header{}
	maps.Copy(own, h)
	maps.DeleteFunc(own, func(name string, _ []string) bool { return strings.HasPrefix(name, "Nats-") })
	own.Set(idHeader, cmp.Or(h.Get(idHeader), h.Get(jetstream.MsgIDHeader)))
	return own
}

// ownSubject returns the subject of a message without what travelling has added: the
// partition, and the listener that it was sent back to.
func ownSubject(subject string) string {
	if rest, ok := strings.CutPrefix(subject, "again."); ok {
		_, subject, _ = strings.Cut(rest, ".") // after the listener's name
	}
	return withoutPartition(subject)
}

func short(reason string) string {
	if len(reason) > 1000 {
		reason = strings.ToValidUTF8(reason[:1000], "") + "..."
	}
	return reason
}

// Letters goes through everything in DEAD, the oldest first.
func (b *Broker) Letters(ctx context.Context) iter.Seq2[Letter, error] {
	return func(yield func(Letter, error) bool) {
		dead, err := b.js.Stream(ctx, "DEAD")
		if err != nil {
			yield(Letter{}, err)
			return
		}
		for number := uint64(1); ; {
			// The first message with this number or a higher one.
			raw, err := dead.GetMsg(ctx, number, jetstream.WithGetMsgSubject("dead.>"))
			if errors.Is(err, jetstream.ErrMsgNotFound) {
				return
			}
			if err != nil {
				yield(Letter{}, err)
				return
			}
			if !yield(toRead(raw), nil) {
				return
			}
			number = raw.Sequence + 1
		}
	}
}

func toRead(raw *jetstream.RawStreamMsg) Letter {
	listener, subject, _ := strings.Cut(strings.TrimPrefix(raw.Subject, "dead."), ".")
	tries, _ := strconv.Atoi(raw.Header.Get(triesHeader))
	returns, _ := strconv.Atoi(raw.Header.Get(returnsHeader))
	return Letter{
		Number: raw.Sequence, Listener: listener, Subject: subject, About: raw.Header.Get(aboutHeader),
		Header: raw.Header, Data: raw.Data,
		Class: Class(raw.Header.Get(classHeader)), Reason: raw.Header.Get(reasonHeader),
		Tries: tries, Returns: returns, PutAside: raw.Time,
	}
}

// SendBack gives a letter to its listener again, and to nobody else. Call it when the
// reason is gone, for example because the bug is fixed.
func (b *Broker) SendBack(ctx context.Context, number uint64) error {
	dead, err := b.js.Stream(ctx, "DEAD")
	if err != nil {
		return err
	}
	raw, err := dead.GetMsg(ctx, number)
	if err != nil {
		return fmt.Errorf("letter %d: %w", number, err)
	}
	l := toRead(raw)
	// A command has one listener, so it goes back the way it came. The others who heard
	// of an event have done their work, so it goes to a subject that only one hears.
	subject := l.Subject
	if strings.HasPrefix(subject, "event.") {
		subject = "again." + l.Listener + "." + subject
	}
	msg := nats.NewMsg(inPartition(subject, l.About))
	msg.Data = l.Data
	msg.Header = ownHeader(l.Header)
	for _, name := range []string{classHeader, reasonHeader, triesHeader} {
		msg.Header.Del(name)
	}
	msg.Header.Set(returnsHeader, strconv.Itoa(l.Returns+1))
	// Under its old ID, the broker could take it for a repeat and throw it away.
	msg.Header.Set(jetstream.MsgIDHeader, fmt.Sprintf("letter-%d", number))
	if _, err := b.js.PublishMsg(ctx, msg); err != nil {
		return fmt.Errorf("letter %d stays in DEAD: %w", number, err)
	}
	return dead.DeleteMsg(ctx, number)
}
