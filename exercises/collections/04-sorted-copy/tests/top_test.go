package top

import (
	"slices"
	"testing"
)

func TestTop(t *testing.T) {
	cases := []struct {
		name     string
		in, want []int
	}{
		{"the three largest come first", []int{5, 9, 1, 7}, []int{9, 7, 5}},
		{"equal payments are both kept", []int{4, 4, 1}, []int{4, 4, 1}},
		{"a short list is returned whole", []int{2, 3}, []int{3, 2}},
		{"no payments gives none", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Top(slices.Clone(c.in)); !slices.Equal(got, c.want) {
				t.Errorf("Top(%v) = %v, want %v", c.in, got, c.want)
			}
		})
	}
	t.Run("the caller's order is kept", func(t *testing.T) {
		in := []int{5, 9, 1, 7}
		Top(in)
		if want := []int{5, 9, 1, 7}; !slices.Equal(in, want) {
			t.Errorf("after Top, the caller's slice is %v, want %v", in, want)
		}
	})
}
