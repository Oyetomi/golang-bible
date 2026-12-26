package network_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"meridian/internal/network"
	"meridian/internal/network/fakenet"
)

// strange is a notice from a network that has learned a new word.
var strange = strings.NewReplacer("N-70211", "N-70999", `"rsn_cd":"31"`, `"rsn_cd":"77"`).Replace(newCase)

// ears write down what they hear. As long as deaf is set, they return it.
type ears struct {
	heard []string
	deaf  error
}

func (e *ears) hear(_ context.Context, n network.News) error {
	if e.deaf != nil {
		return e.deaf
	}
	e.heard = append(e.heard, inWords(n))
	return nil
}

func TestCollect(t *testing.T) {
	run := func(name string, check func(t *testing.T, fake *fakenet.Network, desk *ears, layer *network.Layer)) {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake, client := far(t)
				desk := &ears{}
				check(t, fake, desk, network.NewLayer(client, desk.hear, network.NewMemoryRecords()))
			})
		})
	}

	run("news is handed over in our words, and the mailbox is empty", func(t *testing.T, fake *fakenet.Network, desk *ears, layer *network.Layer) {
		fake.Chargeback(fakenet.Example)
		left := collect(t, layer)
		wantHeard(t, desk, inWords(d17))
		wantLeft(t, left, fake)
	})

	run("a notice that nobody understands doesn't stop the ones behind it", func(t *testing.T, fake *fakenet.Network, desk *ears, layer *network.Layer) {
		fake.Put("N-70999", strange)
		fake.Chargeback(fakenet.Example)
		fake.Close("88-1042", "1", "ACQ")
		collect(t, layer)
		if len(desk.heard) != 2 {
			t.Errorf("we heard %d pieces of news, want the 2 that came after the strange one: %q", len(desk.heard), desk.heard)
		}
	})

	run("it stays in the mailbox, and we are told which one it is and why", func(t *testing.T, fake *fakenet.Network, desk *ears, layer *network.Layer) {
		fake.Put("N-70999", strange)
		fake.Chargeback(fakenet.Example)
		left := collect(t, layer)
		wantLeft(t, left, fake, "N-70999")
		if e, ok := errors.AsType[*network.TranslationError](left[0].Err); !ok || e.Value != "77" {
			t.Errorf("the reason is %q, want the *TranslationError about 77", left[0].Err)
		}
		if string(left[0].Raw) != strange {
			t.Errorf("Raw is %s\nwant the notice as the network wrote it: %s", left[0].Raw, strange)
		}
	})

	run("nothing is acknowledged before we have dealt with it", func(t *testing.T, fake *fakenet.Network, desk *ears, layer *network.Layer) {
		fake.Chargeback(fakenet.Example)
		desk.deaf = errors.New("the database is down")
		left := collect(t, layer)
		wantLeft(t, left, fake, "N-70211")
		if !errors.Is(left[0].Err, desk.deaf) {
			t.Errorf("the reason is %q, want %q", left[0].Err, desk.deaf)
		}
		desk.deaf = nil
		wantLeft(t, collect(t, layer), fake)
		wantHeard(t, desk, inWords(d17))
	})

	run("a notice that comes twice is heard twice, in the same words", func(t *testing.T, fake *fakenet.Network, desk *ears, layer *network.Layer) {
		fake.Chargeback(fakenet.Example)
		fake.Repeat()
		wantLeft(t, collect(t, layer), fake)
		wantHeard(t, desk, inWords(d17), inWords(d17))
	})

	run("a network that is down is an error, and not an empty mailbox", func(t *testing.T, fake *fakenet.Network, desk *ears, layer *network.Layer) {
		fake.Next(fakenet.Fail(503, "SYS"))
		if _, err := layer.Collect(t.Context()); !network.TryAgain(err) {
			t.Errorf("Collect returned the error %s, want one to try again after", kind(err))
		}
	})
}

func collect(t *testing.T, layer *network.Layer) []network.Left {
	t.Helper()
	left, err := layer.Collect(t.Context())
	if err != nil {
		t.Errorf("Collect returned the error %q, want nil: the network itself is fine", err)
	}
	return left
}

func wantHeard(t *testing.T, desk *ears, want ...string) {
	t.Helper()
	if !slices.Equal(desk.heard, want) {
		t.Errorf("we heard\n%s\nwant\n%s", strings.Join(desk.heard, "\n"), strings.Join(want, "\n"))
	}
}

// wantLeft checks what Collect says it left, and what really is in the mailbox.
func wantLeft(t *testing.T, left []network.Left, fake *fakenet.Network, want ...string) {
	t.Helper()
	var ids []string
	for _, l := range left {
		ids = append(ids, l.ID)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("Collect says that it left %q, want %q", ids, want)
	}
	if waiting := fake.Waiting(); !slices.Equal(waiting, want) {
		t.Errorf("in the mailbox there is %q, want %q", waiting, want)
	}
}
