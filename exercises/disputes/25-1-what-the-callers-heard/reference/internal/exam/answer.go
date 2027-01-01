package exam

import (
	"errors"
	"net"
)

// An Answer is what a caller knows after a request.
type Answer string

const (
	Yes     Answer = "yes"     // it's kept
	No      Answer = "no"      // it hasn't happened, and it won't
	Unknown Answer = "unknown" // it may have happened
)

// AnswerOf says what a caller knows. The status is the one of the answer, such as 201. err
// is what the HTTP client returned, and then there is no status.
func AnswerOf(status int, err error) Answer {
	if err != nil {
		if call, ok := errors.AsType[*net.OpError](err); ok && call.Op == "dial" {
			return No // nobody picked up, so nobody has heard the question
		}
		return Unknown // the line broke, or we gave up waiting. The work may be done.
	}
	switch {
	case status >= 200 && status < 300:
		return Yes
	case status >= 400 && status < 500:
		return No // somebody has looked at it, and refused
	}
	return Unknown // a 500 can come after the commit, too
}
