package messaging_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
)

// patient has short pauses, so that a test sees every try at once.
func patient(tries int) messaging.Options {
	return messaging.Options{RetryAfter: time.Millisecond, LongestPause: 5 * time.Millisecond, Tries: tries, Log: silent}
}

func letters(t *testing.T, b *messaging.Broker) []messaging.Letter {
	t.Helper()
	var all []messaging.Letter
	for l, err := range b.Letters(t.Context()) {
		if err != nil {
			t.Fatalf("Letters: %v", err)
		}
		all = append(all, l)
	}
	return all
}

// brief describes letters in a line each.
func brief(all []messaging.Letter) string {
	var s strings.Builder
	for _, l := range all {
		fmt.Fprintf(&s, "\n  letter %d from %s: %s, %d tries, sent back %d times, %s: %.60q", l.Number, l.Listener, l.Class, l.Tries, l.Returns, l.Reason, l.Data)
	}
	return cmp.Or(s.String(), "none")
}

// finish waits until the broker has nothing more for a listener that count messages
// were published for. It ends the test when a message comes again and again.
func finish(t *testing.T, js jetstream.JetStream, stream, name string, count uint64) {
	t.Helper()
	eventually(t, "the broker has nothing more for "+name, func() bool {
		c, err := js.Consumer(t.Context(), stream, name)
		if err != nil {
			t.Fatalf("the broker doesn't know %s: %v", name, err)
		}
		if given := c.CachedInfo().Delivered.Consumer; given > count+50 {
			t.Fatalf("there are %d messages for %s, and the broker has handed it %d. It never ends", count, name, given)
		}
		return settled(t, js, stream, name, count)
	})
}

func TestPutAside(t *testing.T) {
	t.Run("a permanent failure is tried once and put aside, and the line goes on", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(15))
		defer b.Close()
		bad, good := news(t, "D-0"), news(t, "D-17")
		var tried, done diary
		listen(t, b, "notify", opened, func(ctx context.Context, m messaging.Message) error {
			if m.ID == bad.ID {
				_ = tried.handle(ctx, m)
				return messaging.Permanent(errNobody)
			}
			return done.handle(ctx, m)
		})
		publish(t, b, bad)
		publish(t, b, good)
		js := ask(t, srv.URL)
		finish(t, js, "EVENTS", "notify", 2)
		if n := len(tried.got()); n != 1 {
			t.Errorf("the handler said that trying again can't help, and it was called %d times with that message, want 1", n)
		}
		if got := done.got(); !slices.Equal(got, []string{good.ID}) {
			t.Errorf("the message behind it was handled %d times, want 1", len(got))
		}
		all := letters(t, b)
		if len(all) != 1 {
			t.Fatalf("the letters in DEAD: %s; want one", brief(all))
		}
		l := all[0]
		if l.Listener != "notify" || l.Subject != opened || l.Class != messaging.ClassPermanent || l.Tries != 1 || !strings.Contains(l.Reason, errNobody.Error()) {
			t.Errorf("the letter says: listener %q, subject %q, class %q, %d tries, reason %q", l.Listener, l.Subject, l.Class, l.Tries, l.Reason)
		}
	})

	t.Run("a letter has everything that the message came with", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(15))
		defer b.Close()
		listen(t, b, "notify", opened, func(context.Context, messaging.Message) error { return messaging.Permanent(errNobody) })
		m := news(t, "D-0")
		m.CorrelationID, m.CausationID = "request-1", "message-0"
		publish(t, b, m)
		finish(t, ask(t, srv.URL), "EVENTS", "notify", 1)
		all := letters(t, b)
		if len(all) != 1 {
			t.Fatalf("the letters in DEAD: %s; want one", brief(all))
		}
		l := all[0]
		if string(l.Data) != string(m.Data) {
			t.Errorf("the message said %s, and the letter says %s", m.Data, l.Data)
		}
		for name, want := range map[string]string{
			"Meridian-Id": m.ID, "Meridian-Time": m.Time.Format(time.RFC3339Nano),
			"Meridian-Correlation-Id": "request-1", "Meridian-Causation-Id": "message-0",
		} {
			if got := l.Header.Get(name); got != want {
				t.Errorf("the letter's header %s is %q, want %q", name, got, want)
			}
		}
	})

	t.Run("a temporary failure is tried so many times, and then put aside", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(4))
		defer b.Close()
		var tried diary
		listen(t, b, "notify", opened, func(ctx context.Context, m messaging.Message) error {
			_ = tried.handle(ctx, m)
			return errDown
		})
		publish(t, b, news(t, "D-17"))
		js := ask(t, srv.URL)
		finish(t, js, "EVENTS", "notify", 1)
		if n := len(tried.got()); n != 4 {
			t.Errorf("Tries is 4, and the handler was called %d times", n)
		}
		all := letters(t, b)
		if len(all) != 1 || all[0].Class != messaging.ClassTemporary || all[0].Tries != 4 {
			t.Errorf("the letters in DEAD: %s; want one, temporary, after 4 tries", brief(all))
		}
	})

	t.Run("each pause is longer than the one before", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, messaging.Options{RetryAfter: 40 * time.Millisecond, Tries: 5, Log: silent})
		defer b.Close()
		calls := make(chan time.Time, 100)
		listen(t, b, "notify", opened, func(context.Context, messaging.Message) error { calls <- time.Now(); return errDown })
		publish(t, b, news(t, "D-17"))
		var at []time.Time
		for len(at) < 5 {
			select {
			case call := <-calls:
				at = append(at, call)
			case <-time.After(limit):
				t.Fatalf("Tries is 5, and after %d calls nothing more came in %v", len(at), limit)
			}
		}
		// Pause gives at least half of 40, 80, 160 and 320 ms. The computer can add to a
		// pause and never take away from it, so there's no upper limit here.
		for i, least := range []time.Duration{20, 40, 80, 160} {
			if pause := at[i+1].Sub(at[i]); pause < least*time.Millisecond {
				t.Errorf("RetryAfter is 40ms. After failure %d, the message came again after %v, want at least %v", i+1, pause, least*time.Millisecond)
			}
		}
	})

	t.Run("a message that nobody can read is put aside without a handler", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(3))
		defer b.Close()
		var given diary
		listen(t, b, "notify", opened, given.handle)
		js := ask(t, srv.URL)
		if _, err := js.PublishMsg(t.Context(), &nats.Msg{Subject: opened, Data: []byte("hello?")}); err != nil { // no headers at all
			t.Fatal(err)
		}
		good := news(t, "D-17")
		publish(t, b, good)
		finish(t, js, "EVENTS", "notify", 2)
		if got := given.got(); !slices.Equal(got, []string{good.ID}) {
			t.Errorf("the handler was given %q, want only the message that can be read", got)
		}
		all := letters(t, b)
		if len(all) != 1 || all[0].Class != messaging.ClassMalformed || string(all[0].Data) != "hello?" || all[0].Tries != 1 {
			t.Errorf("the letters in DEAD: %s; want one, malformed, after 1 try, with the content \"hello?\"", brief(all))
		}
	})

	t.Run("a message that ends the program each time isn't handled for ever", func(t *testing.T) {
		srv := natstest.Start(t)
		o := patient(2)
		o.AckWait = 100 * time.Millisecond
		var given diary
		before := connect(t, srv.URL, o)
		listen(t, before, "notify", opened, given.handle) // so that the broker knows notify
		before.Close()
		js := ask(t, srv.URL)
		b := connect(t, srv.URL, o)
		defer b.Close()
		publish(t, b, news(t, "D-0"))
		// The test plays two copies of the program that take the message and die of it.
		notify, err := js.Consumer(t.Context(), "EVENTS", "notify")
		if err != nil {
			t.Fatal(err)
		}
		for i := range 2 {
			if _, err := notify.Next(jetstream.FetchMaxWait(limit)); err != nil {
				t.Fatalf("copy %d of the program wants the message: %v", i+1, err)
			}
		}
		listen(t, b, "notify", opened, given.handle)
		finish(t, js, "EVENTS", "notify", 1)
		if n := len(given.got()); n != 0 {
			t.Error("Tries is 2, and two copies of the program have died of this message. The handler of the third one got it, too")
		}
		if all := letters(t, b); len(all) != 1 || all[0].Tries != 3 {
			t.Errorf("the letters in DEAD: %s; want one, delivered 3 times", brief(all))
		}
	})

	t.Run("when DEAD doesn't take the letter, the message isn't lost", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(15))
		defer b.Close()
		js := ask(t, srv.URL)
		stream, err := js.Stream(t.Context(), "DEAD")
		if err != nil {
			t.Fatal(err)
		}
		if err := js.DeleteStream(t.Context(), "DEAD"); err != nil {
			t.Fatal(err)
		}
		var tried, done diary
		bad, good := news(t, "D-0"), news(t, "D-17")
		listen(t, b, "notify", opened, func(ctx context.Context, m messaging.Message) error {
			if m.ID == bad.ID {
				_ = tried.handle(ctx, m)
				return messaging.Permanent(errNobody)
			}
			return done.handle(ctx, m)
		})
		publish(t, b, bad)
		publish(t, b, good)
		eventually(t, "the message behind it is handled", func() bool { return slices.Contains(done.got(), good.ID) })
		eventually(t, "the message has come again, or the broker has forgotten it", func() bool {
			return len(tried.got()) > 1 || settled(t, js, "EVENTS", "notify", 2)
		})
		if settled(t, js, "EVENTS", "notify", 2) {
			t.Fatal("there's no letter, and the broker has nothing more for notify. Nobody will ever hear of this message again")
		}
		if _, err := js.CreateStream(t.Context(), stream.CachedInfo().Config); err != nil {
			t.Fatal(err)
		}
		finish(t, js, "EVENTS", "notify", 2)
		if all := letters(t, b); len(all) != 1 {
			t.Errorf("DEAD takes letters again. It has: %s; want one", brief(all))
		}
	})
}

// sendBack sends back the only letter in DEAD.
func sendBack(t *testing.T, b *messaging.Broker) messaging.Letter {
	t.Helper()
	all := letters(t, b)
	if len(all) != 1 {
		t.Fatalf("the letters in DEAD: %s; want one", brief(all))
	}
	if err := b.SendBack(t.Context(), all[0].Number); err != nil {
		t.Fatalf("SendBack(%d) = %v, want nil", all[0].Number, err)
	}
	return all[0]
}

func TestSendBack(t *testing.T) {
	t.Run("an event goes back to the one who couldn't handle it, and to nobody else", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(15))
		defer b.Close()
		fixed := make(chan struct{})
		var notify, archive diary
		var arrived pile[messaging.Message]
		listen(t, b, "archive", opened, archive.handle)
		listen(t, b, "notify", opened, func(ctx context.Context, m messaging.Message) error {
			select {
			case <-fixed:
				_ = arrived.add(ctx, m)
				return notify.handle(ctx, m)
			default:
				return messaging.Permanent(errors.New("a bug"))
			}
		})
		m := news(t, "D-17")
		m.CorrelationID = "request-1"
		publish(t, b, m)
		js := ask(t, srv.URL)
		finish(t, js, "EVENTS", "notify", 1)
		close(fixed)
		sendBack(t, b)
		finish(t, js, "EVENTS", "notify", 2) // it lies in the stream a second time
		finish(t, js, "EVENTS", "archive", 1)
		if n := len(notify.got()); n != 1 {
			t.Fatalf("the bug is fixed and the letter was sent back. notify has handled %d messages, want 1", n)
		}
		if got := arrived.got()[0]; got.ID != m.ID || got.Subject != m.Subject || got.CorrelationID != "request-1" || !got.Time.Equal(m.Time) {
			t.Errorf("it left as    %+v\nand came back as %+v", m, got)
		}
		if n := len(archive.got()); n != 1 {
			t.Errorf("archive had handled the event long before, and was given it %d times", n)
		}
		if n := len(letters(t, b)); n != 0 {
			t.Errorf("the message was sent back, and DEAD still has %d letters", n)
		}
	})

	t.Run("a command goes back as well, and a letter remembers how often", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(15))
		defer b.Close()
		listen(t, b, "network", passOn, func(context.Context, messaging.Message) error { return messaging.Permanent(errors.New("a bug")) })
		publish(t, b, order(t, "D-17"))
		js := ask(t, srv.URL)
		for returns := range 3 {
			finish(t, js, "COMMANDS", "network", uint64(returns)+1)
			if l := sendBack(t, b); l.Returns != returns || l.Tries != 1 {
				t.Errorf("the letter was sent back %d times. It says %d, and %d tries since then, want 1", returns, l.Returns, l.Tries)
			}
		}
	})

	t.Run("orders to the broker in a message's headers aren't copied", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(15))
		defer b.Close()
		listen(t, b, "notify", opened, func(context.Context, messaging.Message) error { return messaging.Permanent(errNobody) })
		js := ask(t, srv.URL)
		msg := nats.NewMsg(opened)
		msg.Header.Set("Meridian-Time", "2027-03-01T09:00:00Z")
		if _, err := js.PublishMsg(t.Context(), msg, jetstream.WithExpectStream("EVENTS")); err != nil {
			t.Fatal(err)
		}
		finish(t, js, "EVENTS", "notify", 1)
		if all := letters(t, b); len(all) != 1 {
			t.Errorf("the message had an order for the broker: only for EVENTS. The letters in DEAD: %s; want one", brief(all))
		}
	})

	t.Run("a letter that isn't there is an error", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, patient(15))
		defer b.Close()
		if err := b.SendBack(t.Context(), 12); err == nil {
			t.Error("SendBack(12) = nil, and there is no letter 12")
		}
	})
}
