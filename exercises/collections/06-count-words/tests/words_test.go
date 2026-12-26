package words

import (
	"maps"
	"testing"
)

func TestCount(t *testing.T) {
	cases := []struct {
		name, message string
		want          map[string]int
	}{
		{"each word is counted", "lost my card", map[string]int{"lost": 1, "my": 1, "card": 1}},
		{"repeats add up whatever their case", "Card lost card CARD", map[string]int{"card": 3, "lost": 1}},
		{"extra spaces are not words", "  card   lost ", map[string]int{"card": 1, "lost": 1}},
		{"an empty message has no words", "", map[string]int{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Count(c.message); !maps.Equal(got, c.want) {
				t.Errorf("Count(%q) = %v, want %v", c.message, got, c.want)
			}
		})
	}
}
