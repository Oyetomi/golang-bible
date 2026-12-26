package checkout

import (
	"errors"
	"math"
	"math/bits"
	"slices"
	"testing"
)

var carts = []struct {
	name  string
	lines []Line
	want  int64
	err   error
}{
	{"an empty cart costs nothing", nil, 0, nil},
	{"each price is multiplied by its quantity", []Line{{1499, 2}, {250, 3}}, 3748, nil},
	{"a free item is allowed", []Line{{0, 9}}, 0, nil},
	{"a negative price is refused", []Line{{-1, 1}}, 0, ErrInvalid},
	{"a quantity of zero is refused", []Line{{100, 0}}, 0, ErrInvalid},
	{"a negative quantity is refused", []Line{{100, -1}}, 0, ErrInvalid},
	{"a free item still needs a valid quantity", []Line{{0, 0}}, 0, ErrInvalid},
	{"a bad line is refused after a good one", []Line{{100, 1}, {100, 0}}, 0, ErrInvalid},
	{"a line that doesn't fit in int64 is refused", []Line{{math.MaxInt64, 2}}, 0, ErrOverflow},
	{"lines that fit alone but not together are refused", []Line{{math.MaxInt64, 1}, {1, 1}}, 0, ErrOverflow},
	{"the largest possible total still works", []Line{{math.MaxInt64, 1}}, math.MaxInt64, nil},
}

func check(t *testing.T, lines []Line, want int64, wantErr error) {
	t.Helper()
	got, err := Total(lines)
	switch {
	case wantErr == nil && (err != nil || got != want):
		t.Errorf("Total(%+v) = %d, %v; want %d and no error", lines, got, err, want)
	case wantErr != nil && (!errors.Is(err, wantErr) || got != 0):
		t.Errorf("Total(%+v) = %d, %v; want 0 and the error %q", lines, got, err, wantErr)
	}
}

func TestTotal(t *testing.T) {
	for _, c := range carts {
		t.Run(c.name, func(t *testing.T) { check(t, c.lines, c.want, c.err) })
	}
	t.Run("every mix of small and huge numbers is exact or refused", func(t *testing.T) {
		values := []int64{math.MinInt64, -1, 0, 1, 2, 3, 1499, math.MaxInt32, 3037000499, 3037000500, math.MaxInt64 / 2, math.MaxInt64}
		for _, price := range values {
			for _, quantity := range values {
				want, wantErr := int64(0), error(nil)
				switch high, low := bits.Mul64(uint64(price), uint64(quantity)); {
				case price < 0 || quantity <= 0:
					wantErr = ErrInvalid
				case high > 0 || low > math.MaxInt64:
					wantErr = ErrOverflow
				default:
					want = int64(low)
				}
				if check(t, []Line{{price, quantity}}, want, wantErr); t.Failed() {
					return // one example is enough to work on
				}
			}
		}
	})
	t.Run("the caller's cart is not changed", func(t *testing.T) {
		for _, c := range carts {
			before := slices.Clone(c.lines)
			Total(c.lines)
			if !slices.Equal(before, c.lines) {
				t.Errorf("the cart was %v before Total and %v after it", before, c.lines)
				copy(c.lines, before)
			}
		}
	})
}
