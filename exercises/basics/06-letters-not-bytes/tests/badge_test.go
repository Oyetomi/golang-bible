package badge

import "testing"

func TestBadge(t *testing.T) {
	cases := []struct {
		name, person, initial string
		length                int
	}{
		{"plain letters work", "Ada", "A", 3},
		{"an accented first letter stays whole", "Élodie", "É", 6},
		{"names in other scripts work", "李小龙", "李", 3},
		{"an empty name has no initial", "", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Initial(c.person); got != c.initial {
				t.Errorf("Initial(%q) = %q, want %q", c.person, got, c.initial)
			}
			if got := Length(c.person); got != c.length {
				t.Errorf("Length(%q) = %d, want %d", c.person, got, c.length)
			}
		})
	}
}
