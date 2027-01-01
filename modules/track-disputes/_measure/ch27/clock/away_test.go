package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/statements"
	"meridian/internal/tax"
	"meridian/internal/tax/faketax"
)

const (
	merchants = 5_000
	places    = 50
)

type wire struct{ to http.Handler }

func (w wire) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	w.to.ServeHTTP(rec, r)
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	return rec.Result(), nil
}

// answers takes 300 ms, as a service far away does.
func slowly(r *http.Request) {
	select {
	case <-time.After(300 * time.Millisecond):
	case <-r.Context().Done():
	}
}

func TestMeasureAway(t *testing.T) {
	fmt.Printf("%d merchants in %d places, one after the other; each answer takes 300 ms\n\n", merchants, places)
	fmt.Printf("%-34s %-22s %9s %9s %14s\n", "the tax service", "we ask", "questions", "have rate", "time")
	for _, day := range []struct {
		name string
		how  func(s *faketax.Service) func(http.ResponseWriter, *http.Request) bool
	}{
		{"works", func(*faketax.Service) func(http.ResponseWriter, *http.Request) bool {
			return func(_ http.ResponseWriter, r *http.Request) bool { slowly(r); return false }
		}},
		{"refuses every fifth question", func(s *faketax.Service) func(http.ResponseWriter, *http.Request) bool {
			return func(w http.ResponseWriter, r *http.Request) bool {
				slowly(r)
				if s.Asked()%5 == 0 {
					w.WriteHeader(503)
					return true
				}
				return false
			}
		}},
		{"goes away after 25 questions", func(s *faketax.Service) func(http.ResponseWriter, *http.Request) bool {
			return func(w http.ResponseWriter, r *http.Request) bool {
				if s.Asked() > 25 {
					<-r.Context().Done()
					return true
				}
				slowly(r)
				return false
			}
		}},
	} {
		for _, way := range []string{"for each merchant", "once for each place"} {
			synctest.Test(t, func(t *testing.T) {
				known := map[string]string{}
				for i := range places {
					known[fmt.Sprint("P", i)] = "19"
				}
				service := faketax.New(known)
				service.Break(day.how(service))
				client := tax.NewClient("http://tax.example", &http.Client{Transport: wire{service}})
				ask := func(ctx context.Context, place string, day time.Time) (statements.Rate, error) {
					n, err := client.Rate(ctx, place, day)
					return statements.Rate(n), err
				}
				if way != "for each merchant" {
					ask = newRates(client.Rate).of
				}
				start, have := time.Now(), 0
				for i := range merchants {
					_, err := ask(t.Context(), fmt.Sprint("P", i%places), lastOfMarch)
					if err == nil {
						have++
					} else if !errors.Is(err, tax.ErrUnavailable) {
						t.Fatal(err)
					}
				}
				fmt.Printf("%-34s %-22s %9d %9d %14s\n", day.name, way, service.Asked(), have, time.Since(start).Round(time.Second))
			})
		}
	}
}
