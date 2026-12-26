package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"meridian/internal/disputes"
)

// errUnauthenticated means that we don't know who is asking.
var errUnauthenticated = &disputes.Error{Kind: kindUnauthenticated, Code: "unauthenticated", Text: "this call needs a token that we know"}

// caller says who sent a request. It believes the token, and nothing else in the
// request: anybody can write any other header, and anything into the body.
func (t Tokens) caller(r *http.Request) (disputes.Caller, error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return disputes.Caller{}, errUnauthenticated
	}
	digest := sha256.Sum256([]byte(token))
	found, caller := false, disputes.Caller{}
	for _, known := range t { // all of them, so the time doesn't say which one it was
		if subtle.ConstantTimeCompare(digest[:], known.digest[:]) == 1 {
			found, caller = true, known.caller
		}
	}
	if !found {
		return disputes.Caller{}, errUnauthenticated
	}
	return caller, nil
}
