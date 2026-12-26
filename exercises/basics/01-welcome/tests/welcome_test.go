package welcome

import "testing"

func TestWelcome(t *testing.T) {
	t.Run("the greeting uses the customer's name", func(t *testing.T) {
		if got, want := Welcome("Ada"), "Welcome to Meridian, Ada."; got != want {
			t.Errorf("Welcome(\"Ada\") = %q, want %q", got, want)
		}
	})
	t.Run("a different customer gets their own name", func(t *testing.T) {
		if got, want := Welcome("Grace"), "Welcome to Meridian, Grace."; got != want {
			t.Errorf("Welcome(\"Grace\") = %q, want %q", got, want)
		}
	})
}
