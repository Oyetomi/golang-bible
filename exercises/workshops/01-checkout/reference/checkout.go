package checkout

import (
	"errors"
	"math"
)

var (
	ErrInvalid  = errors.New("invalid cart line")
	ErrOverflow = errors.New("cart total is too large for int64")
)

// A Line is one product in the cart.
type Line struct {
	PriceCents int64
	Quantity   int64
}

// Total returns the price of the whole cart in cents. It never changes lines.
func Total(lines []Line) (int64, error) {
	var total int64
	for _, line := range lines {
		if line.PriceCents < 0 || line.Quantity <= 0 {
			return 0, ErrInvalid
		}
		// Check before multiplying: a number that wrapped around looks normal.
		if line.PriceCents != 0 && line.Quantity > math.MaxInt64/line.PriceCents {
			return 0, ErrOverflow
		}
		subtotal := line.PriceCents * line.Quantity
		if total > math.MaxInt64-subtotal {
			return 0, ErrOverflow
		}
		total += subtotal
	}
	return total, nil
}
