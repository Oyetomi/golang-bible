package main

import (
	"strings"
	"testing"
)

func TestTokenOfTheCommand(t *testing.T) {
	t.Run("without a token, the command says that it needs one", func(t *testing.T) {
		doWith(t, service(t), "", "show", "D-1").fails(t, "this call needs a token that we know")
	})
	t.Run("with a wrong token, the command fails and doesn't repeat the token", func(t *testing.T) {
		got := doWith(t, service(t), "open-sesame", "show", "D-1")
		got.fails(t, "unauthenticated")
		got.hides(t, "open-sesame")
	})
}

func (r result) hides(t *testing.T, secret string) {
	t.Helper()
	if strings.Contains(r.printed, secret) || r.err != nil && strings.Contains(r.err.Error(), secret) {
		t.Errorf("%s shows the token: it printed %q and returned the error %v", r.command, r.printed, r.err)
	}
}
