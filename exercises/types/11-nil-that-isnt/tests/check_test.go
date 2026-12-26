package check

import "testing"

func TestCheck(t *testing.T) {
	t.Run("a good form gives a real nil", func(t *testing.T) {
		if err := Check("Ada"); err != nil {
			t.Errorf("Check(\"Ada\") != nil: it holds a nil %T, which is not the same as nil", err)
		}
	})
	t.Run("a missing name is still an error", func(t *testing.T) {
		if err := Check(""); err == nil || err.Error() != "name is missing" {
			t.Errorf("Check(\"\") = %v, want \"name is missing\"", err)
		}
	})
}
