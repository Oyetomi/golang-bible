package form

import "testing"

func TestUntouched(t *testing.T) {
	t.Run("variables nobody assigned count as untouched", func(t *testing.T) {
		var name string
		var age int
		var newsletter bool
		if !Untouched(name, age, newsletter) {
			t.Error("Untouched(zero values) = false, want true")
		}
	})
	cases := []struct {
		name       string
		who        string
		age        int
		newsletter bool
	}{
		{"a name means someone started", "Ada", 0, false},
		{"an age means someone started", "", 30, false},
		{"a ticked box means someone started", "", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if Untouched(c.who, c.age, c.newsletter) {
				t.Errorf("Untouched(%q, %d, %v) = true, want false", c.who, c.age, c.newsletter)
			}
		})
	}
}
