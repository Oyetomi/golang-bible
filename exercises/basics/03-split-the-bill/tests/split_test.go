package split

import "testing"

func TestSplit(t *testing.T) {
	cases := []struct {
		name               string
		total, people      int
		wantEach, wantLeft int
	}{
		{"an even bill leaves nothing over", 900, 3, 300, 0},
		{"the cent that can't be shared is reported", 1000, 3, 333, 1},
		{"one person pays everything", 1234, 1, 1234, 0},
		{"a tiny bill can be all remainder", 2, 5, 0, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			each, left := Split(c.total, c.people)
			if each != c.wantEach || left != c.wantLeft {
				t.Errorf("Split(%d, %d) = %d each, %d left; want %d each, %d left", c.total, c.people, each, left, c.wantEach, c.wantLeft)
			}
			if each*c.people+left != c.total {
				t.Errorf("the parts add up to %d, not %d", each*c.people+left, c.total)
			}
		})
	}
}
