package messaging_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
)

var passOn = messaging.CommandSubject(contracts.PassEvidenceOn{})

// order returns the command to pass a dispute's evidence on to the card network.
func order(t *testing.T, disputeID string) messaging.Message {
	t.Helper()
	m, err := messaging.NewCommand(t.Context(), contracts.PassEvidenceOn{DisputeID: disputeID}, time.Date(2027, time.March, 5, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCommands(t *testing.T) {
	t.Run("a command waits in a stream until somebody does it, and then it's gone", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		if err := b.Publish(t.Context(), order(t, "D-17")); err != nil {
			t.Fatalf("Publish = %v, want nil: a command needs a stream, too", err)
		}
		js := ask(t, srv.URL)
		stream, err := js.StreamNameBySubject(t.Context(), passOn)
		if err != nil {
			t.Fatal(err)
		}
		kept := func() uint64 {
			s, err := js.Stream(t.Context(), stream)
			if err != nil {
				t.Fatal(err)
			}
			return s.CachedInfo().State.Msgs
		}
		if got := kept(); got != 1 {
			t.Errorf("nobody has done the command yet, and the stream has %d messages, want 1", got)
		}
		var done diary
		listen(t, b, "network", passOn, done.handle)
		eventually(t, "the broker has nothing more for network", func() bool { return settled(t, js, stream, "network", 1) })
		if got := done.got(); len(got) != 1 {
			t.Errorf("the command was done %d times, want 1", len(got))
		}
		if got := kept(); got != 0 {
			t.Errorf("the command is done, and the stream still has %d messages, want 0", got)
		}
	})

	t.Run("two copies of the program share the commands", func(t *testing.T) {
		srv := natstest.Start(t)
		first, second := connect(t, srv.URL, quick), connect(t, srv.URL, quick)
		defer first.Close()
		defer second.Close()
		var done diary
		for _, b := range []*messaging.Broker{first, second} {
			if err := b.Subscribe(t.Context(), "network", []string{passOn}, done.handle); err != nil {
				t.Fatalf("Subscribe: %v", err)
			}
		}
		for range 50 {
			publish(t, first, order(t, "D-17"))
		}
		js := ask(t, srv.URL)
		stream, err := js.StreamNameBySubject(t.Context(), passOn)
		if err != nil {
			t.Fatal(err)
		}
		eventually(t, "the broker has nothing more for network", func() bool { return settled(t, js, stream, "network", 50) })
		times := map[string]int{}
		for _, id := range done.got() {
			times[id]++
		}
		if len(times) != 50 || len(done.got()) != 50 {
			t.Errorf("50 commands; %d different ones were done, and %d in all", len(times), len(done.got()))
		}
	})

	t.Run("a second part that wants the same command is refused", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, quick)
		defer b.Close()
		nothing := func(context.Context, messaging.Message) error { return nil }
		if err := b.Subscribe(t.Context(), "network", []string{passOn}, nothing); err != nil {
			t.Fatalf("Subscribe(network) = %v, want nil", err)
		}
		err := b.Subscribe(t.Context(), "archive", []string{passOn}, nothing)
		if err == nil {
			t.Error("Subscribe(archive) = nil, so the evidence would be passed on twice. Want an error, because network has this command already")
		} else if !strings.Contains(err.Error(), "archive") {
			t.Errorf("the error is %q; it should name archive, who was refused", err)
		}
	})

	t.Run("an event stays, also for a part that comes later", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		var notify, archive diary
		listen(t, b, "notify", opened, notify.handle)
		publish(t, b, news(t, "D-17"))
		js := ask(t, srv.URL)
		eventually(t, "the broker has nothing more for notify", func() bool { return settled(t, js, "EVENTS", "notify", 1) })
		if err := b.Subscribe(t.Context(), "archive", []string{opened}, archive.handle); err != nil {
			t.Fatalf("Subscribe(archive) = %v, want nil: news is for everybody", err)
		}
		eventually(t, "the broker has nothing more for archive", func() bool { return settled(t, js, "EVENTS", "archive", 1) })
		if got := archive.got(); len(got) != 1 {
			t.Errorf("archive came after notify was done and was given %d messages, want 1", len(got))
		}
	})
}
