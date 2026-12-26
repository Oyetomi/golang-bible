package checkout

import "errors"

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
		// TODO: use the quantity, refuse bad lines, and refuse overflow.
		total += line.PriceCents
	}
	return total, nil
}
