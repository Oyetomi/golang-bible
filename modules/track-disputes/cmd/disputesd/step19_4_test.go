package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
	"meridian/internal/public"
)

func TestTellOutside(t *testing.T) {
	t.Parallel()
	happened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	ctx := messaging.Follow(t.Context(), messaging.Message{ID: "m-88", CorrelationID: "c-7", Time: happened})
	first := public.DisputeOpenedV1{DisputeID: "D-17", MerchantID: "M-4", Round: 1, AmountCents: 4250, Currency: "USD"}
	news := &listOfNews{}
	for range 2 { // our own message comes twice
		if err := tellOutside(ctx, news, first, public.Lift(first)); err != nil {
			t.Fatal(err)
		}
	}
	all := news.all()
	if len(all) != 4 {
		t.Fatalf("two forms were told twice, and %d messages left; want 4", len(all))
	}
	for i, m := range all {
		if want := []string{"event.public.dispute_opened_v1", "event.public.dispute_opened_v2"}[i%2]; m.Subject != want {
			t.Errorf("message %d is %s; want %s", i+1, m.Subject, want)
		}
		if !m.Time.Equal(happened) || m.CorrelationID != "c-7" || m.About != "D-17" {
			t.Errorf("%s says it happened at %v, in the thread %q, about %q; want %v, c-7 and D-17", m.Subject, m.Time, m.CorrelationID, m.About, happened)
		}
	}
	if all[0].ID == all[1].ID {
		t.Errorf("both forms have the ID %q, so the broker would throw the second one away as a repeat", all[0].ID)
	}
	if all[0].ID != all[2].ID || all[1].ID != all[3].ID {
		t.Errorf("our message came twice, and the outside got the IDs %q and then %q; want the same, or nobody can tell that it's a repeat", []string{all[0].ID, all[1].ID}, []string{all[2].ID, all[3].ID})
	}

	down := errors.New("the broker is down")
	if err := tellOutside(ctx, &listOfNews{refuse: down}, first); !errors.Is(err, down) {
		t.Errorf("the broker is down, and tellOutside returned %v; want that error, or nobody tries again", err)
	}
}

func TestOutsideHearsOfDisputes(t *testing.T) {
	t.Parallel()
	broker := natstest.Start(t)
	s := startService(t, quickly, func(with *setup) { with.natsURL = broker.URL })
	// The finance team's program. All that it shares with ours is the broker.
	finance, err := messaging.Connect(t.Context(), broker.URL, messaging.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer finance.Close()
	news := &listOfNews{}
	subjects := []string{
		messaging.EventSubject(public.DisputeOpenedV1{}), messaging.EventSubject(public.DisputeOpenedV2{}), messaging.EventSubject(public.DisputeClosedV1{}),
	}
	if err := finance.Subscribe(t.Context(), "finance", subjects, news.Publish); err != nil {
		t.Fatal(err)
	}
	d := s.open(t)
	s.answer(t, d.ID)
	s.outcome(t, d.ID, "won")
	given := s.open(t)
	if got, err := s.acme.AcceptDisputeWithResponse(t.Context(), given.ID); err != nil || got.JSON200 == nil {
		t.Fatalf("giving up %s: %v, %s", given.ID, err, said(got))
	}
	want := []string{
		"dispute_closed_v1 " + d.ID + " won", "dispute_closed_v1 " + given.ID + " accepted",
		"dispute_opened_v1 " + d.ID, "dispute_opened_v1 " + given.ID,
		"dispute_opened_v2 " + d.ID, "dispute_opened_v2 " + given.ID,
	}
	soon(t, func() error {
		var got []string
		for _, m := range news.all() {
			name, ok := strings.CutPrefix(m.Subject, "event.public.")
			if !ok {
				continue
			}
			var e public.DisputeClosedV1
			if err := json.Unmarshal(m.Data, &e); err != nil {
				return err
			}
			got = append(got, strings.TrimSpace(name+" "+e.DisputeID+" "+e.How))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			return fmt.Errorf("the outside has read\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
		return nil
	})
}
