package messaging_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// say returns a layer that writes down when a message passes it.
func say(name string, heard *[]string) messaging.Middleware {
	return func(next messaging.Handler) messaging.Handler {
		return func(ctx context.Context, m messaging.Message) error {
			*heard = append(*heard, name+" in")
			err := next(ctx, m)
			*heard = append(*heard, name+" out")
			return err
		}
	}
}

// call runs handle and turns a panic that gets out into a failure that can be read.
func call(t *testing.T, handle messaging.Handler, m messaging.Message) (err error) {
	t.Helper()
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("the panic %q got out. In a running program it would have ended everything", v)
		}
	}()
	return handle(t.Context(), m)
}

// A desk is a carrier without a queue. The test hands each message to the listener
// itself, and gets back what the outermost layer returns.
type desk struct{ handle messaging.Handler }

func (d *desk) Subscribe(_ context.Context, _ string, _ []string, handle messaging.Handler) error {
	d.handle = handle
	return nil
}

func (d *desk) Close() {}

// A turn is what Count was told.
type turn struct {
	listener string
	took     time.Duration
	err      error
}

// notify starts a router with one listener, notify, whose handler is work. It returns
// the handler with all its layers, and what Count is told.
func notify(t *testing.T, log *slog.Logger, work func(context.Context, contracts.DisputeOpened) error) (messaging.Handler, *pile[turn]) {
	t.Helper()
	d, turns := new(desk), new(pile[turn])
	r := messaging.NewRouter(d, log)
	r.Count = func(listener string, _ messaging.Message, took time.Duration, err error) {
		_ = turns.add(context.Background(), turn{listener, took, err})
	}
	r.Listen("notify", messaging.On(work))
	start(t, r)
	return d.handle, turns
}

func TestLayers(t *testing.T) {
	t.Run("the first layer sees a message first and its result last", func(t *testing.T) {
		var heard []string
		handle := messaging.Wrap(func(context.Context, messaging.Message) error {
			heard = append(heard, "handler")
			return nil
		}, say("a", &heard), say("b", &heard), say("c", &heard))
		_ = call(t, handle, news(t, "D-17"))
		if want := []string{"a in", "b in", "c in", "handler", "c out", "b out", "a out"}; !slices.Equal(heard, want) {
			t.Errorf("Wrap(handler, a, b, c):\ngot  %v\nwant %v", heard, want)
		}
	})

	t.Run("without a layer, the handler stays as it is", func(t *testing.T) {
		want := errors.New("the mail server is down")
		handle := messaging.Wrap(func(context.Context, messaging.Message) error { return want })
		if err := call(t, handle, news(t, "D-17")); err != want {
			t.Errorf("got %v, want %v", err, want)
		}
	})

	t.Run("a panic becomes an error that says what happened, and where", func(t *testing.T) {
		handle := messaging.Recovery(func(context.Context, messaging.Message) error {
			var amounts map[string]int
			amounts["D-17"] = 4250 // a nil map
			return nil
		})
		err := call(t, handle, news(t, "D-17"))
		p, ok := errors.AsType[*messaging.Panic](err)
		if !ok {
			t.Fatalf("the handler panicked, and the error is %v, want a *Panic", err)
		}
		if !strings.Contains(err.Error(), "nil map") {
			t.Errorf("the error says %q; it should say what the handler panicked with", err)
		}
		if !bytes.Contains(p.Stack, []byte("step16_2_test.go")) {
			t.Errorf("the stack doesn't lead to the line that panicked:\n%s", p.Stack)
		}
	})

	t.Run("without a panic, Recovery changes nothing", func(t *testing.T) {
		down := errors.New("the mail server is down")
		for _, want := range []error{nil, down} {
			handle := messaging.Recovery(func(context.Context, messaging.Message) error { return want })
			if err := call(t, handle, news(t, "D-17")); err != want {
				t.Errorf("the handler returned %v, and Recovery returned %v", want, err)
			}
		}
	})

	t.Run("one line in the log for each turn, with the listener and the correlation id", func(t *testing.T) {
		var out bytes.Buffer
		handle, _ := notify(t, slog.New(slog.NewTextHandler(&out, nil)), func(_ context.Context, e contracts.DisputeOpened) error {
			if e.DisputeID == "D-22" {
				return errors.New("the mail server is down")
			}
			return nil
		})
		out.Reset() // Start has a line of its own
		good, bad := news(t, "D-17"), news(t, "D-22")
		_ = call(t, handle, good)
		_ = call(t, handle, bad)
		for _, m := range []messaging.Message{good, bad} {
			lines := 0
			for line := range strings.Lines(out.String()) {
				if strings.Contains(line, "correlation="+m.CorrelationID) && strings.Contains(line, "listener=notify") {
					lines++
				}
			}
			if lines != 1 {
				t.Errorf("%d lines have listener=notify and correlation=%s, want 1. The log:\n%s", lines, m.CorrelationID, out.String())
			}
		}
		if !strings.Contains(out.String(), "the mail server is down") {
			t.Errorf("the log doesn't say why D-22 failed:\n%s", out.String())
		}
	})

	t.Run("every turn is counted, with its time and its result", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			down := errors.New("the mail server is down")
			handle, turns := notify(t, silent, func(_ context.Context, e contracts.DisputeOpened) error {
				time.Sleep(200 * time.Millisecond) // no time at all in the bubble
				if e.DisputeID == "D-22" {
					return down
				}
				return nil
			})
			_ = call(t, handle, news(t, "D-17"))
			_ = call(t, handle, news(t, "D-22"))
			got := turns.got()
			if len(got) != 2 {
				t.Fatalf("2 messages were handled, and Count was called %d times", len(got))
			}
			if got[0].listener != "notify" || got[0].err != nil || got[0].took < 200*time.Millisecond {
				t.Errorf("about D-17, Count was told %+v; want notify, at least 200ms, no error", got[0])
			}
			if !errors.Is(got[1].err, down) {
				t.Errorf("D-22 failed, and Count was told %v", got[1].err)
			}
		})
	})

	t.Run("a handler that hands on its context is cut off after 3 seconds", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handle, turns := notify(t, silent, func(ctx context.Context, _ contracts.DisputeOpened) error {
				select { // a mail server that doesn't answer for an hour
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Hour):
					return nil
				}
			})
			begin := time.Now()
			err := call(t, handle, news(t, "D-17"))
			if took := time.Since(begin); !errors.Is(err, context.DeadlineExceeded) || took != 3*time.Second {
				t.Fatalf("the handler returned after %v with %v; want 3s and %v", took, err, context.DeadlineExceeded)
			}
			if got := turns.got(); len(got) != 1 || !errors.Is(got[0].err, context.DeadlineExceeded) {
				t.Errorf("a turn that was cut off has failed, and Count was told %+v", got)
			}
		})
	})

	t.Run("a panic is logged and counted like any other failure", func(t *testing.T) {
		var out bytes.Buffer
		handle, turns := notify(t, slog.New(slog.NewTextHandler(&out, nil)), func(context.Context, contracts.DisputeOpened) error {
			panic("nobody expected this")
		})
		if err := call(t, handle, news(t, "D-17")); err == nil {
			t.Error("the handler panicked, and the result is nil, so the message counts as done")
		}
		if got := turns.got(); len(got) != 1 || got[0].err == nil {
			t.Errorf("Count was told %+v, want one failure", got)
		}
		if !strings.Contains(out.String(), "nobody expected this") {
			t.Errorf("the log doesn't say what the panic was:\n%s", out.String())
		}
	})
}
