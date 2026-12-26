package recent

import (
	"slices"
	"testing"
)

func TestRecent(t *testing.T) {
	cases := []struct {
		name  string
		items []int
		n     int
		want  []int
	}{
		{"the last two come back in order", []int{1, 2, 3, 4, 5}, 2, []int{4, 5}},
		{"asking for more than there is returns everything", []int{1, 2}, 9, []int{1, 2}},
		{"asking for none returns none", []int{1, 2}, 0, nil},
		{"an empty history stays empty", nil, 3, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Recent(c.items, c.n); !slices.Equal(got, c.want) {
				t.Errorf("Recent(%v, %d) = %v, want %v", c.items, c.n, got, c.want)
			}
		})
	}
}
