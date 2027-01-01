package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"meridian/internal/files"
	"meridian/internal/pgtest"
	"meridian/internal/statements"
	"meridian/internal/tax"
	"meridian/internal/tax/faketax"
)

var lastOfMarch = time.Date(2027, time.March, 31, 0, 0, 0, 0, time.UTC)

// office answers for a tax service in memory, and counts.
type office struct {
	rates map[string]int
	err   error
	asked int
}

func (o *office) ask(_ context.Context, place string, _ time.Time) (int, error) {
	o.asked++
	if o.err != nil {
		return 0, o.err
	}
	if rate, ok := o.rates[place]; ok {
		return rate, nil
	}
	return 0, tax.ErrUnknownPlace
}

func TestOneQuestionForEachPlace(t *testing.T) {
	o := &office{rates: map[string]int{"OR": 1900, "MT": 0}}
	r := newRates(o.ask)
	for range 100 {
		for place, want := range map[string]statements.Rate{"OR": 1900, "MT": 0} {
			if got, err := r.of(t.Context(), place, lastOfMarch); err != nil || got != want {
				t.Fatalf("the rate of %s is %s, %v; want %s", place, got, err, want)
			}
		}
	}
	if o.asked != 2 {
		t.Errorf("200 merchants in 2 places cost %d questions, want 2", o.asked)
	}
	if _, err := r.of(t.Context(), "OR", lastOfMarch.AddDate(0, 1, 0)); err != nil || o.asked != 3 {
		t.Errorf("another month can have another rate, so we have to ask again: %d questions, %v; want 3", o.asked, err)
	}
}

func TestWhenTheServiceGoesAway(t *testing.T) {
	o := &office{rates: map[string]int{"OR": 1900}}
	r := newRates(o.ask)
	if _, err := r.of(t.Context(), "OR", lastOfMarch); err != nil {
		t.Fatal(err)
	}
	o.err = tax.ErrUnavailable
	for range 50 {
		if got, err := r.of(t.Context(), "WA", lastOfMarch); !errors.Is(err, tax.ErrUnavailable) {
			t.Fatalf("nobody told us the rate of WA, and we take %s, %v; want ErrUnavailable", got, err)
		}
	}
	if o.asked != 2 {
		t.Errorf("the service is away, and 50 merchants asked it %d times, want once. Each time costs 20 seconds", o.asked-1)
	}
	if got, err := r.of(t.Context(), "OR", lastOfMarch); err != nil || got != 1900 {
		t.Errorf("we know the rate of OR since this morning, and get %s, %v; want 19%%", got, err)
	}
}

func TestAWrongPlaceIsOneMerchantsTrouble(t *testing.T) {
	o := &office{rates: map[string]int{"OR": 1900}}
	r := newRates(o.ask)
	if got, err := r.of(t.Context(), "ORR", lastOfMarch); !errors.Is(err, tax.ErrUnknownPlace) {
		t.Errorf("the place ORR isn't there, and we take %s, %v; want ErrUnknownPlace", got, err)
	}
	if got, err := r.of(t.Context(), "OR", lastOfMarch); err != nil || got != 1900 {
		t.Errorf("after that, the rate of OR is %s, %v; want 19%%", got, err)
	}
}

func TestAMonthWithTroubleInTheMiddle(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("2027-03-05.txt", "H;2027-03-05\nD-17;M-4;1500\nD-21;M-9;1930\nT;3430\n")
	service := faketax.New(map[string]string{"OR": "19", "WA": "7.25"})
	server := httptest.NewServer(service)
	defer server.Close()
	t.Setenv("DATABASE_URL", pgtest.URL(t))
	t.Setenv("FILES", filepath.Join(dir, "files"))
	t.Setenv("TAX_URL", server.URL)
	t.Setenv("TODAY", "2027-04-01")
	t.Setenv("MERCHANTS", write("merchants.json", `{
		"M-4": {"LegalName": "Acme Coffee Roasters LLC", "Address": ["12 Mill Road"], "Place": "OR"},
		"M-9": {"LegalName": "Harbour Hotels Inc.", "Address": ["1 Pier"], "Place": "WA"}}`))
	service.Break(func(w http.ResponseWriter, r *http.Request) bool {
		if r.FormValue("place") != "WA" {
			return false
		}
		w.WriteHeader(http.StatusForbidden) // a refusal, so that the test doesn't wait
		return true
	})
	var out bytes.Buffer
	if err := run(t.Context(), []string{"issue", "2027-03", dir}, &out); !errors.Is(err, tax.ErrRefused) {
		t.Fatalf("there's no rate for Harbour Hotels, and the program says %v; want ErrRefused", err)
	}
	if got := out.String(); !strings.Contains(got, "M-4   17.85 USD") || strings.Contains(got, "M-9") || !strings.Contains(got, "new files: 1\n") {
		t.Errorf("Acme should have its statement and its file, and Harbour Hotels nothing yet:\n%s", got)
	}
	service.Break(nil)
	out.Reset()
	if err := run(t.Context(), []string{"issue", "2027-03", dir}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "MS-2027-000001  M-4") || !strings.Contains(got, "MS-2027-000002  M-9   20.70 USD") {
		t.Errorf("the second run should keep Acme's number and give Harbour Hotels the next one:\n%s", got)
	}
	store, err := files.NewDir(filepath.Join(dir, "files"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if list, err := store.List(t.Context()); err != nil || len(list) != 2 {
		t.Errorf("there are %d files for 2 statements, %v", len(list), err)
	}
}
