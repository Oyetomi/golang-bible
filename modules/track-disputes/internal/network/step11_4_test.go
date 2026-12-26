package network_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/network"
	"meridian/internal/network/fakenet"
)

const courier = "courier record: delivered 20 February to 14 Harbour Street, Flat 3, signed for"

// forgetful records lose the first thing that they are asked to keep.
type forgetful struct {
	*network.MemoryRecords
	failed bool
}

func (f *forgetful) Keep(ctx context.Context, p network.PassedOn) error {
	if !f.failed {
		f.failed = true
		return errors.New("the database is down")
	}
	return f.MemoryRecords.Keep(ctx, p)
}

func TestPassOn(t *testing.T) {
	first := network.Ref{Case: "88-1042", Round: 1}
	run := func(name string, records network.Records, check func(t *testing.T, fake *fakenet.Network, layer *network.Layer)) {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake, client := far(t)
				fake.Chargeback(fakenet.Example) // on 1 March; an answer counts until the end of 25 March
				check(t, fake, network.NewLayer(client, (&ears{}).hear, records))
			})
		})
	}
	wantOne := func(t *testing.T, fake *fakenet.Network) {
		t.Helper()
		if got := fake.Evidence("88-1042"); !slices.Equal(got, []string{courier}) {
			t.Errorf("the network has %d pieces of evidence for this round: %q\nwant the courier's record, once", len(got), got)
		}
	}
	// The network's clock shows whole minutes, and this test starts at nine o'clock.
	nine := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

	records := network.NewMemoryRecords()
	run("the network has the evidence, and we have written down when", records, func(t *testing.T, fake *fakenet.Network, layer *network.Layer) {
		time.Sleep(4*24*time.Hour + 2*time.Hour + 30*time.Second)
		want := nine.AddDate(0, 0, 4).Add(2 * time.Hour)
		p, err := layer.PassOn(t.Context(), first, courier)
		if err != nil {
			t.Fatalf("PassOn returned the error %q, want nil", err)
		}
		if p.Ref != first || p.Receipt == "" || !p.At.Equal(want) {
			t.Errorf("PassOn = %+v\nwant round %+v, the network's receipt, and the network's time: %v", p, first, want)
		}
		if kept, ok, _ := records.Find(t.Context(), first); !ok || kept != p {
			t.Errorf("in our records there is %+v, want what PassOn returned: %+v", kept, p)
		}
		wantOne(t, fake)
	})

	run("the answer got lost: the second try isn't a second rebuttal", network.NewMemoryRecords(), func(t *testing.T, fake *fakenet.Network, layer *network.Layer) {
		fake.Next(fakenet.LoseAnswer())
		if _, err := layer.PassOn(t.Context(), first, courier); !network.TryAgain(err) {
			t.Fatalf("the first PassOn returned the error %s, want one to try again after", kind(err))
		}
		time.Sleep(3 * time.Hour)
		p, err := layer.PassOn(t.Context(), first, courier)
		if err != nil {
			t.Fatalf("the network has had the evidence since nine o'clock, and the second PassOn returned the error %s", kind(err))
		}
		if !p.At.Equal(nine) {
			t.Errorf("we wrote down that the network got it at %v, want %v: that's when it first arrived", p.At, nine)
		}
		wantOne(t, fake)
	})

	run("we couldn't write it down: the second try finds out what happened", &forgetful{MemoryRecords: network.NewMemoryRecords()}, func(t *testing.T, fake *fakenet.Network, layer *network.Layer) {
		if _, err := layer.PassOn(t.Context(), first, courier); err == nil {
			t.Fatal("PassOn returned nil, although nothing was written down")
		}
		time.Sleep(time.Hour)
		p, err := layer.PassOn(t.Context(), first, courier)
		if err != nil || !p.At.Equal(nine) {
			t.Errorf("the second PassOn = %+v and the error %s, want the time %v and no error", p, kind(err), nine)
		}
		wantOne(t, fake)
	})

	run("what is written down isn't sent again", network.NewMemoryRecords(), func(t *testing.T, fake *fakenet.Network, layer *network.Layer) {
		if _, err := layer.PassOn(t.Context(), first, courier); err != nil {
			t.Fatal(err)
		}
		fake.Next(fakenet.Fail(503, "SYS")) // anybody who asks the network now gets this
		if _, err := layer.PassOn(t.Context(), first, courier); err != nil {
			t.Errorf("the second PassOn asked the network again: %s", kind(err))
		}
	})

	run("the second round has an answer of its own", network.NewMemoryRecords(), func(t *testing.T, fake *fakenet.Network, layer *network.Layer) {
		if _, err := layer.PassOn(t.Context(), first, courier); err != nil {
			t.Fatal(err)
		}
		again := fakenet.Example
		again.Stage, again.RspBy = "2", "270430"
		fake.Chargeback(again)
		if _, err := layer.PassOn(t.Context(), network.Ref{Case: "88-1042", Round: 2}, "a photo of the signature"); err != nil {
			t.Errorf("PassOn for round 2 returned the error %s", kind(err))
		}
		if got := fake.Evidence("88-1042"); len(got) != 2 {
			t.Errorf("the network has %q, want one piece of evidence for each round", got)
		}
	})

	run("too late for the network isn't too late for the merchant", network.NewMemoryRecords(), func(t *testing.T, fake *fakenet.Network, layer *network.Layer) {
		time.Sleep(time.Date(2027, time.March, 26, 5, 0, 0, 0, time.UTC).Sub(nine)) // midnight after 25 March, by the network's clock
		_, err := layer.PassOn(t.Context(), first, courier)
		if !errors.Is(err, network.ErrTooLate) || network.TryAgain(err) {
			t.Errorf("PassOn returned the error %s, want ErrTooLate of package network, which no second try can mend", kind(err))
		}
		if errors.Is(err, disputes.ErrTooLate) {
			t.Error("the error says that the merchant was late, and it was us")
		}
	})
}
