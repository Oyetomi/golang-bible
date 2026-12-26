package account

import "testing"

func TestNew(t *testing.T) {
	t.Run("a good account keeps its values", func(t *testing.T) {
		got, err := New("Ada", 500)
		if want := (Account{Owner: "Ada", Cents: 500}); err != nil || got != want {
			t.Errorf("New(\"Ada\", 500) = %+v, %v; want %+v and no error", got, err, want)
		}
	})
	t.Run("spaces around the name are dropped", func(t *testing.T) {
		if got, _ := New(" Ada ", 0); got.Owner != "Ada" {
			t.Errorf("the owner is %q, want \"Ada\"", got.Owner)
		}
	})
	bad := []struct {
		name, owner string
		cents       int
	}{
		{"an account without an owner is refused", "", 500},
		{"spaces are not a name", "   ", 500},
		{"a negative balance is refused", "Ada", -1},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			got, err := New(c.owner, c.cents)
			if err == nil {
				t.Fatalf("New(%q, %d) returned no error", c.owner, c.cents)
			}
			if got != (Account{}) {
				t.Errorf("New(%q, %d) returned %+v with its error, want an empty Account", c.owner, c.cents, got)
			}
		})
	}
}
