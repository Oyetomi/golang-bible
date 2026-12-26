package network_test

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/network"
	"meridian/internal/network/fakenet"
)

// far is a fake card network in March 2027, and a client that talks to it. Nothing
// leaves the test: the connection between them is in memory. Use it in a bubble of
// package synctest, where ten minutes are over at once.
func far(t *testing.T) (*fakenet.Network, *network.Client) {
	t.Helper()
	start := time.Now()
	fake := fakenet.New(func() time.Time {
		return time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC).Add(time.Since(start))
	})
	server := httptest.NewTestServer(t, fake)
	return fake, network.NewClient("http://network.example", "our-key", server.Client())
}

func TestClient(t *testing.T) {
	t.Run("a notice stays in the mailbox until it is acknowledged", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fake, client := far(t)
			fake.Chargeback(fakenet.Example)
			for range 2 {
				notices, err := client.Notices(t.Context())
				if err != nil || len(notices) != 1 {
					t.Fatalf("Notices returned %d notices and the error %v, want one notice", len(notices), err)
				}
			}
			for range 2 { // the second time, it's gone already, and that's fine
				if err := client.Ack(t.Context(), "N-70211"); err != nil {
					t.Fatalf("Ack returned the error %q, want nil", err)
				}
			}
			if left := fake.Waiting(); len(left) != 0 {
				t.Errorf("after Ack, %v is still in the mailbox", left)
			}
		})
	})

	for _, tc := range []struct {
		name    string
		trouble fakenet.Trouble
		want    error
		again   bool
	}{
		{"a network that needs an hour is told to forget it", fakenet.Slow(time.Hour), network.ErrUnavailable, true},
		{"503 means try again", fakenet.Fail(503, "SYS"), network.ErrUnavailable, true},
		{"500 means try again", fakenet.Fail(500, "SYS"), network.ErrUnavailable, true},
		{"429 means that we ask too often, so try again", fakenet.Fail(429, "SLOW_DOWN"), network.ErrUnavailable, true},
		{"a line that breaks means try again", fakenet.LoseAnswer(), network.ErrUnavailable, true},
		{"400 means that asking again won't help", fakenet.Fail(400, "BAD_REQ"), network.ErrRefused, false},
		{"401 means that asking again won't help", fakenet.Fail(401, "WHO_ARE_YOU"), network.ErrRefused, false},
		{"RSP_LATE has a meaning of its own", fakenet.Fail(409, "RSP_LATE"), network.ErrTooLate, false},
		{"a web page with status 200 isn't an answer", fakenet.Say("<html>Welcome to the guest network</html>"), network.ErrUnreadable, false},
		{"an answer of 8 MB is more than we take", fakenet.Flood(8 << 20), network.ErrUnreadable, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake, client := far(t)
				fake.Next(tc.trouble)
				start := time.Now()
				_, err := client.Notices(t.Context())
				if took := time.Since(start); took > time.Minute {
					t.Errorf("the client waited for %v, want less than a minute", took)
				}
				if !errors.Is(err, tc.want) {
					t.Fatalf("Notices returned the error\n%s\nwant %s", kind(err), kind(tc.want))
				}
				if got := network.TryAgain(err); got != tc.again {
					t.Errorf("TryAgain = %v for the error %q, want %v", got, err, tc.again)
				}
				if errors.Unwrap(err) == nil {
					t.Errorf("the error %q doesn't say what happened: it has no cause", err)
				}
			})
		})
	}

	t.Run("after trouble, the network is asked again and answers", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fake, client := far(t)
			fake.Chargeback(fakenet.Example)
			fake.Next(fakenet.Fail(503, "SYS"))
			client.Notices(t.Context())
			if notices, err := client.Notices(t.Context()); err != nil || len(notices) != 1 {
				t.Errorf("the second Notices returned %d notices and the error %v, want one notice", len(notices), err)
			}
		})
	})
}

// kind writes an error out, cut short, with the kind that chapter 5 gave it.
func kind(err error) string {
	if err == nil {
		return "nil"
	}
	text := err.Error()
	if len(text) > 200 {
		text = text[:200] + "..."
	}
	return strings.TrimSpace(text) + " (kind: " + string(disputes.KindOf(err)) + ")"
}
