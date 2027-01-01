package tax_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"meridian/internal/tax"
	"meridian/internal/tax/faketax"
)

// contract is what we rely on, and nothing else. Whoever breaks it breaks us.
func contract(t *testing.T, url, place string) {
	client := tax.NewClient(url, http.DefaultClient)
	first, err := client.Rate(t.Context(), place, lastOfMarch)
	if err != nil {
		t.Fatalf("the rate of %s: %v", place, err)
	}
	if again, err := client.Rate(t.Context(), place, lastOfMarch); err != nil || again != first {
		t.Errorf("the same day gives %d and then %d, %v. We ask once and remember it", first, again, err)
	}
	if _, err := client.Rate(t.Context(), "nowhere", lastOfMarch); !errors.Is(err, tax.ErrUnknownPlace) {
		t.Errorf("a place that isn't there: %v, want ErrUnknownPlace", err)
	}
}

func TestTheStandInKeepsTheContract(t *testing.T) {
	server := httptest.NewServer(faketax.New(map[string]string{"OR": "19"}))
	defer server.Close()
	contract(t, server.URL, "OR")
}

// TestTheRealServiceKeepsTheContract runs every night, and not with every change: when
// it fails, somebody else has changed something.
func TestTheRealServiceKeepsTheContract(t *testing.T) {
	url := os.Getenv("TAX_URL")
	if url == "" {
		t.Skip("TAX_URL isn't set")
	}
	contract(t, url, os.Getenv("TAX_PLACE"))
}
