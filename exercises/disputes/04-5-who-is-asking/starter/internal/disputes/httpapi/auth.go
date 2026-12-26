package httpapi

import (
	"errors"
	"net/http"

	"meridian/internal/disputes"
)

// errUnauthenticated means that we don't know who is asking.
var errUnauthenticated = errors.New("this call needs a token that we know")

// caller says who sent a request. It believes what the request says about itself.
func (t Tokens) caller(r *http.Request) (disputes.Caller, error) {
	if id := r.Header.Get("X-Merchant-ID"); id != "" {
		return disputes.Caller{MerchantID: id}, nil
	}
	return disputes.Caller{Staff: true}, nil // our own tools send no id
}
