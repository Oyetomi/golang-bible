package lookup

import "testing"

func TestDescribe(t *testing.T) {
	accounts := map[string]int{"ada": 500, "bob": 0}
	cases := []struct{ name, who, want string }{
		{"money is shown", "ada", "500 cents"},
		{"an empty account exists", "bob", "empty"},
		{"a missing account is not an empty one", "eve", "no such account"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Describe(accounts, c.who); got != c.want {
				t.Errorf("Describe(accounts, %q) = %q, want %q", c.who, got, c.want)
			}
		})
	}
	t.Run("a nil map has no accounts", func(t *testing.T) {
		if got := Describe(nil, "ada"); got != "no such account" {
			t.Errorf("Describe(nil, \"ada\") = %q, want \"no such account\"", got)
		}
	})
}
