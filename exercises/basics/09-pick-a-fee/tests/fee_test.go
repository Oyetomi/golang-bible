package fee

import "testing"

func TestFee(t *testing.T) {
	cases := []struct {
		name, method string
		want         int
		known        bool
	}{
		{"cards cost 30", "card", 30, true},
		{"bank transfers cost 10", "bank", 10, true},
		{"wallets share the bank fee", "wallet", 10, true},
		{"internal payments are free but known", "internal", 0, true},
		{"an unknown method is reported", "carrier pigeon", 0, false},
		{"names must match exactly", "Card", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, known := Fee(c.method)
			if got != c.want || known != c.known {
				t.Errorf("Fee(%q) = %d, %v; want %d, %v", c.method, got, known, c.want, c.known)
			}
		})
	}
}
