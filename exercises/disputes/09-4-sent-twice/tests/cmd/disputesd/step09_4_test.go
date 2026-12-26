package main

import (
	"errors"
	"net/http"
	"sync"
	"testing"

	"meridian/api"
)

func TestEarlyCreditTwice(t *testing.T) {
	give := func(t *testing.T, s *service, id string, in api.NewEarlyCredit) *api.GiveEarlyCreditResponse {
		t.Helper()
		got, err := s.staff.GiveEarlyCreditWithResponse(t.Context(), id, in)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	t.Run("the answer gets lost, and the same request again gives nothing twice", func(t *testing.T) {
		t.Parallel()
		lose := false
		s := startService(t, overWire(func(r *http.Request, send http.RoundTripper) (*http.Response, error) {
			res, err := send.RoundTrip(r)
			if err == nil && lose { // the service has done its work, and nobody hears of it
				res.Body.Close()
				return nil, errors.New("the connection broke")
			}
			return res, err
		}))
		d := s.open(t)
		in := api.NewEarlyCredit{ID: "F-301", AmountCents: 2000, Currency: "USD", SeenVersion: &d.Version}
		lose = true
		if _, err := s.staff.GiveEarlyCreditWithResponse(t.Context(), d.ID, in); err == nil {
			t.Fatal("the test wanted to lose this answer, and it came")
		}
		lose = false
		if got := give(t, s, d.ID, in); got.JSON200 == nil || len(got.JSON200.EarlyCredits) != 1 || got.JSON200.Version != 2 {
			t.Errorf("after an answer that got lost, the same request came again, and %s; want 200, one early credit and version 2", said(got))
		}
	})
	t.Run("ten copies of one request at the same moment give one credit, and all of them hear yes", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		d := s.open(t)
		var copies sync.WaitGroup
		for range 10 {
			copies.Go(func() {
				got, err := s.staff.GiveEarlyCreditWithResponse(t.Context(), d.ID, api.NewEarlyCredit{ID: "F-301", AmountCents: 2000, Currency: "USD"})
				if err != nil {
					t.Error(err)
				} else if got.JSON200 == nil {
					t.Errorf("one of ten copies: %s; want 200 for each", said(got))
				}
			})
		}
		copies.Wait()
		if now := s.read(t, d.ID); len(now.EarlyCredits) != 1 || now.Version != 2 {
			t.Errorf("after ten copies of one request there are %d early credits and version %d; want 1 and 2", len(now.EarlyCredits), now.Version)
		}
	})
	t.Run("two people who both looked at version 1 can't both give a credit", func(t *testing.T) {
		t.Parallel()
		s := startService(t)
		d := s.open(t)
		answers := make([]*api.GiveEarlyCreditResponse, 2)
		var people sync.WaitGroup
		for i, number := range []string{"F-301", "F-302"} {
			people.Go(func() {
				got, err := s.staff.GiveEarlyCreditWithResponse(t.Context(), d.ID, api.NewEarlyCredit{ID: number, AmountCents: 2000, Currency: "USD", SeenVersion: &d.Version})
				if err != nil {
					t.Error(err)
				}
				answers[i] = got
			})
		}
		people.Wait()
		yes, outdated := 0, 0
		for _, got := range answers {
			switch {
			case got != nil && got.JSON200 != nil:
				yes++
			case got != nil && got.JSON409 != nil && got.JSON409.Code == "outdated":
				outdated++
			}
		}
		if yes != 1 || outdated != 1 || len(s.read(t, d.ID).EarlyCredits) != 1 {
			t.Errorf("both credits fit, and both people had seen version 1. %d heard yes and %d heard outdated, and there are %d credits; want one of each, and one credit", yes, outdated, len(s.read(t, d.ID).EarlyCredits))
		}
	})
}
