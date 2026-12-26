package messaging_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
)

func TestThread(t *testing.T) {
	// carriers are the two ways a message can travel. The thread must hold in both.
	carriers := map[string]func(t *testing.T) (messaging.Publisher, messaging.Subscriber, func()){
		"bus": func(t *testing.T) (messaging.Publisher, messaging.Subscriber, func()) {
			b := messaging.NewBus(10)
			return b, b, b.Close
		},
		"broker": func(t *testing.T) (messaging.Publisher, messaging.Subscriber, func()) {
			b := connect(t, natstest.Start(t).URL, quick)
			return b, b, b.Close
		},
	}
	for _, name := range []string{"bus", "broker"} {
		t.Run("a request, its news and what follows from it share one id, through the "+name, func(t *testing.T) {
			p, s, stop := carriers[name](t)
			defer stop()
			type step struct {
				m   messaging.Message
				ctx string
			}
			first, second := make(chan step, 1), make(chan step, 1)
			// Whenever evidence is sent, somebody has to pass it on.
			listen(t, s, "policy", sent, func(ctx context.Context, m messaging.Message) error {
				first <- step{m, messaging.Correlation(ctx)}
				next, err := messaging.NewCommand(ctx, contracts.PassEvidenceOn{DisputeID: "D-17"}, time.Now())
				if err != nil {
					return err
				}
				return p.Publish(ctx, next)
			})
			listen(t, s, "network", passOn, func(ctx context.Context, m messaging.Message) error {
				second <- step{m, messaging.Correlation(ctx)}
				return nil
			})
			handler := messaging.Correlate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				m, err := messaging.NewEvent(r.Context(), contracts.EvidenceSent{DisputeID: "D-17", MerchantID: "M-4"}, time.Now())
				if err != nil {
					t.Error(err)
				} else if err := p.Publish(r.Context(), m); err != nil {
					t.Error(err)
				}
			}))
			answer := httptest.NewRecorder()
			handler.ServeHTTP(answer, httptest.NewRequest("POST", "/disputes/D-17/evidence", nil))
			id := answer.Header().Get(messaging.CorrelationHeader)
			if id == "" {
				t.Fatalf("the answer has no %s", messaging.CorrelationHeader)
			}
			wait := func(what string, c chan step) step {
				t.Helper()
				select {
				case got := <-c:
					return got
				case <-time.After(limit):
					t.Fatalf("no %s in %v", what, limit)
					return step{}
				}
			}
			event, command := wait("event", first), wait("command", second)
			if event.m.CorrelationID != id {
				t.Errorf("the request has id %q, and the event has CorrelationID %q, want the same", id, event.m.CorrelationID)
			}
			if event.m.CausationID != "" {
				t.Errorf("the event has CausationID %q, want none: a request led to it, and no message", event.m.CausationID)
			}
			if event.ctx != id {
				t.Errorf("in the handler of the event, Correlation(ctx) = %q, want %q", event.ctx, id)
			}
			if command.m.CorrelationID != id {
				t.Errorf("the request has id %q, and the command has CorrelationID %q, want the same", id, command.m.CorrelationID)
			}
			if command.m.CausationID != event.m.ID {
				t.Errorf("the command has CausationID %q, want the event's ID, %q", command.m.CausationID, event.m.ID)
			}
			if command.ctx != id {
				t.Errorf("in the handler of the command, Correlation(ctx) = %q, want %q", command.ctx, id)
			}
		})
	}

	t.Run("without a request, a message begins a thread of its own", func(t *testing.T) {
		m, other := news(t, "D-17"), news(t, "D-18")
		if m.CorrelationID != m.ID || m.CausationID != "" {
			t.Errorf("ID %q, CorrelationID %q, CausationID %q; want the ID as CorrelationID, and no cause", m.ID, m.CorrelationID, m.CausationID)
		}
		if m.CorrelationID == other.CorrelationID {
			t.Errorf("two messages that have nothing to do with each other share the CorrelationID %q", m.CorrelationID)
		}
	})

	t.Run("two requests never share an id, whatever the caller sends", func(t *testing.T) {
		handler := messaging.Correlate(http.NotFoundHandler())
		ids := map[string]bool{}
		for range 2 {
			r := httptest.NewRequest("GET", "/disputes/D-17", nil)
			r.Header.Set(messaging.CorrelationHeader, "chosen-by-a-stranger")
			answer := httptest.NewRecorder()
			handler.ServeHTTP(answer, r)
			ids[answer.Header().Get(messaging.CorrelationHeader)] = true
		}
		if len(ids) != 2 || ids["chosen-by-a-stranger"] {
			t.Errorf("two requests got the ids %v, want two new ones", ids)
		}
	})
}
