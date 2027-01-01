package tax_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/tax"
	"meridian/internal/tax/faketax"
)

var lastOfMarch = time.Date(2027, time.March, 31, 0, 0, 0, 0, time.UTC)

// A wire hands a request straight to the service, without a network. So a test inside
// synctest can wait for 20 seconds in no time.
type wire struct{ to http.Handler }

func (w wire) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	w.to.ServeHTTP(rec, r)
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	return rec.Result(), nil
}

func newClient(rates map[string]string) (*tax.Client, *faketax.Service) {
	service := faketax.New(rates)
	return tax.NewClient("http://tax.example", &http.Client{Transport: wire{service}}), service
}

func answer(status int, body string) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(status)
		w.Write([]byte(body))
		return true
	}
}

func TestRatesAreReadExactly(t *testing.T) {
	client, _ := newClient(map[string]string{"OR": "19", "WA": "7.25", "NV": "7.5", "MT": "0"})
	for place, want := range map[string]int{"OR": 1900, "WA": 725, "NV": 750, "MT": 0} {
		if got, err := client.Rate(t.Context(), place, lastOfMarch); err != nil || got != want {
			t.Errorf("the rate of %s is %d, %v; want %d hundredths of a percent", place, got, err, want)
		}
	}
}

func TestNoRateIsNotZeroPercent(t *testing.T) {
	for _, body := range []string{`{}`, `{"percent":null}`, `{"percent":""}`, `{"percent":"-3"}`, `{"percent":"190"}`, `{"percent":"7.125"}`, `<html>Welcome</html>`} {
		client, service := newClient(nil)
		service.Break(answer(200, body))
		if rate, err := client.Rate(t.Context(), "OR", lastOfMarch); !errors.Is(err, tax.ErrUnreadable) {
			t.Errorf("the service answers %s, and we take %d hundredths of a percent, %v; want ErrUnreadable", body, rate, err)
		}
	}
}

func TestSomeAnswersDontChange(t *testing.T) {
	for _, tt := range []struct {
		what   string
		status int
		want   error
	}{
		{"a place that nobody knows", 404, tax.ErrUnknownPlace},
		{"a question that it doesn't allow", 403, tax.ErrRefused},
	} {
		synctest.Test(t, func(t *testing.T) {
			client, service := newClient(nil)
			service.Break(answer(tt.status, `{}`))
			if _, err := client.Rate(t.Context(), "XX", lastOfMarch); !errors.Is(err, tt.want) {
				t.Errorf("%s: %v, want %v", tt.what, err, tt.want)
			}
			if service.Asked() != 1 {
				t.Errorf("%s: we asked %d times, and the answer can't change. Once is enough", tt.what, service.Asked())
			}
		})
	}
}

func TestAShortFailureIsNotNoticed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, service := newClient(map[string]string{"OR": "19"})
		service.Break(func(w http.ResponseWriter, r *http.Request) bool {
			return service.Asked() <= 3 && answer(503, "")(w, r)
		})
		if rate, err := client.Rate(t.Context(), "OR", lastOfMarch); err != nil || rate != 1900 {
			t.Errorf("the service was gone for three questions, and we got %d, %v; want 1900", rate, err)
		}
	})
}

func TestItSaysHowLongItNeeds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, service := newClient(map[string]string{"OR": "19"})
		start := time.Now()
		var early time.Duration
		service.Break(func(w http.ResponseWriter, r *http.Request) bool {
			since := time.Since(start)
			if since >= 7*time.Second {
				return false
			}
			if since > 0 {
				early = since
			}
			w.Header().Set("Retry-After", "7")
			return answer(429, "")(w, r)
		})
		if rate, err := client.Rate(t.Context(), "OR", lastOfMarch); err != nil || rate != 1900 {
			t.Errorf("after the 7 seconds that the service asked for, we have %d, %v; want 1900", rate, err)
		}
		if early > 0 || service.Asked() != 2 {
			t.Errorf("the service asked for 7 seconds of rest, and got %d questions in all, want 2", service.Asked())
		}
	})
}

func TestWeGiveUpInTime(t *testing.T) {
	for _, tt := range []struct {
		what string
		how  func(http.ResponseWriter, *http.Request) bool
	}{
		{"refuses everybody", answer(503, "")},
		{"never answers", func(_ http.ResponseWriter, r *http.Request) bool { <-r.Context().Done(); return true }},
	} {
		t.Run(tt.what, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, service := newClient(nil)
				service.Break(tt.how)
				start := time.Now()
				_, err := client.Rate(t.Context(), "OR", lastOfMarch)
				if !errors.Is(err, tax.ErrUnavailable) {
					t.Errorf("a service that %s: %v, want ErrUnavailable", tt.what, err)
				}
				// The last try may begin just before the 20 seconds are over.
				if took := time.Since(start); took < 10*time.Second || took > 23*time.Second {
					t.Errorf("a service that %s: we gave up after %v, want about 20 seconds", tt.what, took.Round(time.Millisecond))
				}
				if n := service.Asked(); n < 4 || n > 40 {
					t.Errorf("a service that %s got %d questions in that time", tt.what, n)
				}
			})
		})
	}
}

func TestStopMeansNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, service := newClient(nil)
		service.Break(answer(503, ""))
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		start := time.Now()
		if _, err := client.Rate(ctx, "OR", lastOfMarch); err == nil {
			t.Error("a service that refuses everybody gave us a rate")
		}
		if took := time.Since(start); took != time.Second {
			t.Errorf("our caller had one second, and we came back after %v", took)
		}
	})
}
