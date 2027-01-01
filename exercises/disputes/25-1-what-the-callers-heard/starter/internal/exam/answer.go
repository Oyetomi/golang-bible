package exam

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
	if err != nil || status >= 300 {
		return No
	}
	return Yes
}
