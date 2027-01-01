package compat_test

import (
	"slices"
	"strings"
	"testing"

	"meridian/internal/compat"
)

func TestLosses(t *testing.T) {
	const opened = `{"dispute_id":"D-17","amount_cents":4250,"currency":"USD","urgent":false}`
	for _, tc := range []struct {
		name, old, today string
		want             []string
	}{
		{"nothing changes", opened, opened, nil},
		{"the fields are in another order", opened, `{"urgent":true,"currency":"JPY","amount_cents":1,"dispute_id":"D-18"}`, nil},
		{"a field joins", opened, `{"dispute_id":"D-17","amount_cents":4250,"currency":"USD","urgent":false,"round":2}`, nil},
		{"a field goes", opened, `{"dispute_id":"D-17","amount_cents":4250,"currency":"USD"}`, []string{"urgent: gone"}},
		{"a field gets another name", opened, `{"dispute_id":"D-17","amount_minor":4250,"currency":"USD","urgent":false}`, []string{"amount_cents: gone"}},
		{"a number becomes a text", opened, `{"dispute_id":"D-17","amount_cents":"42.50","currency":"USD","urgent":false}`, []string{"amount_cents: was a number, is a text"}},
		{"a value is null now", opened, `{"dispute_id":"D-17","amount_cents":4250,"currency":null,"urgent":false}`, []string{"currency: was a text, is null"}},
		{"it was null before, and has a value now", `{"case_ref":null}`, `{"case_ref":"88-1042"}`, nil},
		{"it was null before, and is gone now", `{"id":"D-17","case_ref":null}`, `{"id":"D-17"}`, []string{"case_ref: gone"}},
		{"two fields move into an object", opened, `{"dispute_id":"D-17","amount":{"minor":4250,"currency":"USD"},"urgent":false}`, []string{"amount_cents: gone", "currency: gone"}},
		{"a field inside an object goes", `{"amount":{"minor":4250,"currency":"USD"}}`, `{"amount":{"minor":4250}}`, []string{"amount.currency: gone"}},
		{"two levels down, a kind changes", `{"a":{"b":{"c":1}}}`, `{"a":{"b":{"c":"1"}}}`, []string{"a.b.c: was a number, is a text"}},
		{"entries of a list lose a field", `{"credits":[{"id":"F-301","cents":2000}]}`, `{"credits":[{"id":"F-301","cents":2000},{"id":"F-302"}]}`, []string{"credits[].cents: gone"}},
		{"the list is empty today", `{"credits":[{"id":"F-301"}]}`, `{"credits":[]}`, nil},
		{"the list was empty before", `{"credits":[]}`, `{"credits":[{"id":"F-301"}]}`, nil},
		{"a list becomes a single object", `{"credits":[{"id":"F-301"}]}`, `{"credits":{"id":"F-301"}}`, []string{"credits: was a list, is an object"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := compat.Losses([]byte(tc.old), []byte(tc.today))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("before: %s\ntoday:  %s\nan old reader loses [%s]; want [%s]", tc.old, tc.today, strings.Join(got, "; "), strings.Join(tc.want, "; "))
			}
		})
	}
	t.Run("an example that isn't JSON is an error", func(t *testing.T) {
		if _, err := compat.Losses([]byte(`{"a":`), []byte(`{}`)); err == nil {
			t.Error("the old example breaks off in the middle, and Losses returned no error")
		}
		if _, err := compat.Losses([]byte(`{}`), []byte(`hello`)); err == nil {
			t.Error("today's example isn't JSON, and Losses returned no error")
		}
	})
}
