package group

import (
	"slices"
	"testing"
)

func TestByDay(t *testing.T) {
	got := ByDay([]Payment{{"Mon", 100}, {"Tue", 250}, {"Mon", 300}})
	t.Run("every payment of a day is kept in order", func(t *testing.T) {
		if want := []Payment{{"Mon", 100}, {"Mon", 300}}; !slices.Equal(got["Mon"], want) {
			t.Errorf("Monday has %v, want %v", got["Mon"], want)
		}
	})
	t.Run("days are kept apart", func(t *testing.T) {
		if want := []Payment{{"Tue", 250}}; !slices.Equal(got["Tue"], want) {
			t.Errorf("Tuesday has %v, want %v", got["Tue"], want)
		}
	})
	t.Run("only days with payments appear", func(t *testing.T) {
		if len(got) != 2 {
			t.Errorf("the result has %d days, want 2", len(got))
		}
	})
}
