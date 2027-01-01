package statements_test

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"meridian/internal/money"
	"meridian/internal/statements"
)

func amount(t testing.TB, minor int64, currency string) money.Money {
	t.Helper()
	m, err := money.New(minor, currency)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// fees makes a line for each amount of cents, all with the same rate.
func fees(t testing.TB, rate statements.Rate, cents ...int64) (lines []statements.Line) {
	t.Helper()
	for i, c := range cents {
		lines = append(lines, statements.Line{Text: fmt.Sprintf("Dispute D-%d", 17+i), Net: amount(t, c, "USD"), Rate: rate})
	}
	return lines
}

func TestTheTaxIsRoundedOnceForEachRate(t *testing.T) {
	tests := []struct {
		rule       string
		lines      []statements.Line
		net, taxes int64
		rates      int
	}{
		{"one fee of 15.00 has 2.85 tax", fees(t, 1900, 1500), 1500, 285, 1},
		{"three fees of 19.30 have 11.00 tax together, and not three times 3.67", fees(t, 1900, 1930, 1930, 1930), 5790, 1100, 1},
		{"ten fees of 0.05 have 0.10 tax together, and not ten times 0.01 or nothing", fees(t, 1900, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5), 50, 10, 1},
		{"each rate has a sum of its own", append(fees(t, 1900, 1930, 1930, 1930), fees(t, 700, 1005, 1005)...), 7800, 1100 + 141, 2},
		{"a rate of 0 is a rate too", append(fees(t, 0, 1500), fees(t, 1900, 1500)...), 3000, 285, 2},
	}
	for _, tt := range tests {
		t.Run(tt.rule, func(t *testing.T) {
			got, err := statements.Add(tt.lines)
			if err != nil {
				t.Fatal(err)
			}
			if got.Net != amount(t, tt.net, "USD") || got.Tax != amount(t, tt.taxes, "USD") {
				t.Errorf("net %s and tax %s, want %s and %s", got.Net, got.Tax, amount(t, tt.net, "USD"), amount(t, tt.taxes, "USD"))
			}
			if got.Total != amount(t, tt.net+tt.taxes, "USD") {
				t.Errorf("total %s, want net and tax together: %s", got.Total, amount(t, tt.net+tt.taxes, "USD"))
			}
			if len(got.Rates) != tt.rates {
				t.Fatalf("%d sums for %d rates", len(got.Rates), tt.rates)
			}
			for i := 1; i < len(got.Rates); i++ {
				if got.Rates[i-1].Rate >= got.Rates[i].Rate {
					t.Errorf("the rates come as %s, %s; want the lowest first, so that two statements look alike", got.Rates[i-1].Rate, got.Rates[i].Rate)
				}
			}
		})
	}
}

func TestHalfACentGoesAwayFromZero(t *testing.T) {
	for _, tt := range []struct {
		rule      string
		net, want int64
		rate      statements.Rate
	}{
		{"half a cent becomes a whole one", 50, 4, 700},
		{"less than half is dropped", 49, 3, 700},
		{"a refund takes back exactly what the charge added", -50, -4, 700},
	} {
		t.Run(tt.rule, func(t *testing.T) {
			got, err := statements.Add(fees(t, tt.rate, tt.net))
			if err != nil {
				t.Fatal(err)
			}
			if got.Tax.Minor() != tt.want {
				t.Errorf("%s of %d cents is %d cents, want %d", tt.rate, tt.net, got.Tax.Minor(), tt.want)
			}
		})
	}
}

func TestAStatementThatCantBeRight(t *testing.T) {
	mixed := append(fees(t, 1900, 1500), statements.Line{Text: "Dispute D-40", Net: amount(t, 4250, "JPY"), Rate: 1900})
	for _, tt := range []struct {
		rule  string
		lines []statements.Line
		want  error
	}{
		{"no lines, no statement", nil, statements.ErrNoLines},
		{"two currencies don't fit on one statement", mixed, money.ErrCurrencies},
		{"no tax above 100 percent", fees(t, 10_001, 1500), statements.ErrRate},
		{"no tax below zero", fees(t, -1, 1500), statements.ErrRate},
		{"an amount too large to work with is refused, and doesn't turn into another one", fees(t, 1900, math.MaxInt64/100), money.ErrTooLarge},
	} {
		t.Run(tt.rule, func(t *testing.T) {
			if got, err := statements.Add(tt.lines); !errors.Is(err, tt.want) {
				t.Errorf("Add = %v, %v; want the error %q", got, err, tt.want)
			}
		})
	}
}
