package goal

import (
	"testing"
	"time"
)

func TestDays(t *testing.T) {
	cases := []struct {
		name               string
		goal, perDay, want int
	}{
		{"a goal of nothing takes no days", 0, 100, 0},
		{"a partial day counts as a day", 250, 100, 3},
		{"the bonus on day seven counts", 800, 100, 7},
		{"without the bonus it takes one day more", 801, 100, 8},
		{"a second bonus arrives on day fourteen", 1600, 100, 14},
		{"saving nothing never starts the loop", 500, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := make(chan int, 1)
			go func() { got <- Days(c.goal, c.perDay) }()
			select {
			case days := <-got:
				if days != c.want {
					t.Errorf("Days(%d, %d) = %d, want %d", c.goal, c.perDay, days, c.want)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("Days(%d, %d) was still looping after 2 seconds", c.goal, c.perDay)
			}
		})
	}
}
