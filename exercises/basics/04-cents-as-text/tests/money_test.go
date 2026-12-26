package money

import "testing"

func TestFormat(t *testing.T) {
	cases := []struct {
		name  string
		cents int
		want  string
	}{
		{"dollars and cents are separated by a point", 1234, "$12.34"},
		{"cents below ten keep their zero", 1205, "$12.05"},
		{"amounts under a dollar start with zero", 7, "$0.07"},
		{"a refund has its minus before the dollar sign", -99, "-$0.99"},
		{"nothing is $0.00", 0, "$0.00"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Format(c.cents); got != c.want {
				t.Errorf("Format(%d) = %q, want %q", c.cents, got, c.want)
			}
		})
	}
}
