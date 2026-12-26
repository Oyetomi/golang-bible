package status

import "fmt"

// Status is the state of a payment. The field is lower case, so other packages
// can't make up new ones.
type Status struct{ name string }

var (
	Pending  = Status{"pending"}
	Paid     = Status{"paid"}
	Refunded = Status{"refunded"}
)

func (s Status) String() string { return s.name }

// IsZero reports whether no status was set.
func (s Status) IsZero() bool { return s == Status{} }

// Parse turns text into one of the known statuses.
func Parse(text string) (Status, error) {
	for _, s := range []Status{Pending, Paid, Refunded} {
		if s.name == text {
			return s, nil
		}
	}
	return Status{}, fmt.Errorf("unknown payment status %q", text)
}
