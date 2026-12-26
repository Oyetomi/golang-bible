package report

import "testing"

func TestLines(t *testing.T) {
	accounts := map[string]int{}
	want := ""
	for c := 'a'; c <= 'p'; c++ {
		accounts[string(c)] = int(c - 'a')
	}
	for c := 'a'; c <= 'p'; c++ {
		want += string(c) + ": " + itoa(int(c-'a')) + "\n"
	}
	t.Run("names are in alphabetical order", func(t *testing.T) {
		if got := Lines(accounts); got != want {
			t.Errorf("the report starts with:\n%.20s\nwant it to start with:\n%.20s", got, want)
		}
	})
	t.Run("the report is identical every time", func(t *testing.T) {
		first := Lines(accounts)
		for range 20 {
			if Lines(accounts) != first {
				t.Fatal("two reports of the same accounts were different")
			}
		}
	})
	t.Run("no accounts gives an empty report", func(t *testing.T) {
		if got := Lines(nil); got != "" {
			t.Errorf("Lines(nil) = %q, want nothing", got)
		}
	})
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
