package fee

import "testing"

func TestYearlyFee(t *testing.T) {
	cases := []struct {
		name                string
		monthly, free, want int
	}{
		{"a year without free months costs twelve payments", 500, 0, 6000},
		{"free months are not charged", 500, 2, 5000},
		{"a fully free year costs nothing", 500, 12, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := YearlyFee(c.monthly, c.free); got != c.want {
				t.Errorf("YearlyFee(%d, %d) = %d, want %d", c.monthly, c.free, got, c.want)
			}
		})
	}
}
