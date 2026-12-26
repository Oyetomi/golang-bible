package unique

import (
	"slices"
	"testing"
)

func TestIDs(t *testing.T) {
	cases := []struct {
		name     string
		in, want []string
	}{
		{"neighbouring repeats are removed", []string{"e1", "e1", "e2"}, []string{"e1", "e2"}},
		{"repeats that arrive later are removed", []string{"e1", "e2", "e1", "e3", "e2"}, []string{"e1", "e2", "e3"}},
		{"the order of arrival is kept", []string{"z", "a", "z"}, []string{"z", "a"}},
		{"no ids gives none", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IDs(c.in); !slices.Equal(got, c.want) {
				t.Errorf("IDs(%v) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}
