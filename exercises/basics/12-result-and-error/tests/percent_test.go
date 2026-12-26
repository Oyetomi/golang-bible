package percent

import "testing"

func TestParse(t *testing.T) {
	good := []struct {
		name, text string
		want       int
	}{
		{"a normal percentage is read", "15%", 15},
		{"zero is a percentage", "0%", 0},
		{"a hundred is still in range", "100%", 100},
	}
	for _, c := range good {
		t.Run(c.name, func(t *testing.T) {
			got, err := Parse(c.text)
			if err != nil || got != c.want {
				t.Errorf("Parse(%q) = %d, %v; want %d and no error", c.text, got, err, c.want)
			}
		})
	}
	bad := []struct{ name, text string }{
		{"a missing sign is an error", "15"},
		{"words are an error", "lots%"},
		{"nothing before the sign is an error", "%"},
		{"above a hundred is an error", "101%"},
		{"below zero is an error", "-1%"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			got, err := Parse(c.text)
			if err == nil {
				t.Fatalf("Parse(%q) = %d and no error, want an error", c.text, got)
			}
			if got != 0 {
				t.Errorf("Parse(%q) returned %d together with an error, want 0", c.text, got)
			}
		})
	}
}
