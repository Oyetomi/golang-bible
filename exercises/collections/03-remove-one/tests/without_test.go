package without

import (
	"slices"
	"testing"
)

func TestWithout(t *testing.T) {
	cases := []struct {
		name string
		i    int
		want []string
	}{
		{"an item in the middle is left out", 1, []string{"a", "c", "d"}},
		{"the first item can go", 0, []string{"b", "c", "d"}},
		{"the last item can go", 3, []string{"a", "b", "c"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Without([]string{"a", "b", "c", "d"}, c.i); !slices.Equal(got, c.want) {
				t.Errorf("Without([a b c d], %d) = %v, want %v", c.i, got, c.want)
			}
		})
	}
	t.Run("the caller's list is untouched", func(t *testing.T) {
		items := []string{"a", "b", "c", "d"}
		Without(items, 1)
		if want := []string{"a", "b", "c", "d"}; !slices.Equal(items, want) {
			t.Errorf("after Without, the caller's list is %v, want %v", items, want)
		}
	})
}
