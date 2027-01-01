package httpapi

import (
	"net/http"

	"meridian/internal/disputes"
)

// Staff lets only Meridian's staff through to next. It's for pages that aren't in our
// contract, because nobody but our own staff uses them.
func (t Tokens) Staff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, err := t.caller(r)
		switch {
		case err != nil:
			http.Error(w, errUnauthenticated.Text, http.StatusUnauthorized)
		case caller != disputes.Caller{Staff: true}:
			http.Error(w, "this page is only for Meridian's staff", http.StatusForbidden)
		default:
			next.ServeHTTP(w, r)
		}
	})
}
