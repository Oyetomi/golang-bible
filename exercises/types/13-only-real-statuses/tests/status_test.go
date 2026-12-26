package status

import "testing"

func TestParse(t *testing.T) {
	t.Run("every known status survives a round trip", func(t *testing.T) {
		for _, want := range []Status{Pending, Paid, Refunded} {
			if got, err := Parse(want.String()); got != want || err != nil {
				t.Errorf("Parse(%q) = %v, %v", want, got, err)
			}
		}
	})
	for name, text := range map[string]string{
		"a typo is refused":               "payed",
		"an empty text is not a status":   "",
		"capital letters are not a match": "Paid",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Parse(text)
			if err == nil {
				t.Fatalf("Parse(%q) = %q and no error", text, got)
			}
			if !got.IsZero() {
				t.Errorf("Parse(%q) returned the status %q with its error", text, got)
			}
		})
	}
}
