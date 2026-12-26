package card

import (
	"fmt"
	"testing"
)

func TestCard(t *testing.T) {
	c := Card{Number: "4242424242421881"}
	t.Run("printing shows the last four digits", func(t *testing.T) {
		if got := fmt.Sprint(c); got != "card ending 1881" {
			t.Errorf("fmt.Sprint(card) = %q, want \"card ending 1881\"", got)
		}
	})
	t.Run("a pointer to a card is protected too", func(t *testing.T) {
		if got := fmt.Sprintf("%v", &c); got != "card ending 1881" {
			t.Errorf("printing &card gives %q, want \"card ending 1881\"", got)
		}
	})
	t.Run("a card inside a list is protected too", func(t *testing.T) {
		if got := fmt.Sprint([]Card{c}); got != "[card ending 1881]" {
			t.Errorf("printing []Card gives %q, want \"[card ending 1881]\"", got)
		}
	})
	t.Run("a number too short to hide is left out", func(t *testing.T) {
		if got := fmt.Sprint(Card{Number: "123"}); got != "card" {
			t.Errorf("printing a short card gives %q, want \"card\"", got)
		}
	})
}
