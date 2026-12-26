package main

import (
	"strings"
	"testing"

	"meridian/internal/disputes/httpapi"
)

func TestTokenList(t *testing.T) {
	t.Run("a list that can't be right is refused, and the error doesn't repeat it", func(t *testing.T) {
		token, entry := httpapi.NewToken("M-4")
		for what, list := range map[string]string{
			"an empty list":                     "",
			"a token in the place of its entry": "M-4=" + token,
			"an entry without a name":           entry[len("M-4"):],
			"half an entry":                     entry[:len(entry)/2],
			"a good entry and a bad one":        entry + ",staff=" + token,
		} {
			_, err := httpapi.ParseTokens(list)
			if err == nil {
				t.Errorf("%s was accepted; want an error", what)
			} else if strings.Contains(err.Error(), token) {
				t.Errorf("%s: the error repeats the token: %v", what, err)
			}
		}
	})
	t.Run("a caller can have two tokens at the same time, so that one can be replaced", func(t *testing.T) {
		_, first := httpapi.NewToken("M-4")
		_, second := httpapi.NewToken("M-4")
		if all, err := httpapi.ParseTokens(first + ", " + second); err != nil || len(all) != 2 {
			t.Errorf("a list with two tokens for M-4 gave %d tokens and the error %v; want 2 and none", len(all), err)
		}
	})
}
