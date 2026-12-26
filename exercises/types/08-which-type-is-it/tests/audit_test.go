package audit

import (
	"io"
	"testing"
)

func TestText(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{"strings are quoted", "refund", `"refund"`},
		{"ints are cents", 500, "500 cents"},
		{"errors show their message", io.EOF, "error: EOF"},
		{"nil is nothing", nil, "nothing"},
		{"other types are named", true, "unknown bool"},
		{"a different size of int is a different type", int64(5), "unknown int64"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Text(c.value); got != c.want {
				t.Errorf("Text(%v) = %q, want %q", c.value, got, c.want)
			}
		})
	}
}
