package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"meridian/internal/disputes"
)

// Tokens says which token belongs to whom. It doesn't hold the tokens, only their
// SHA-256 digests. So nobody can get in with what they read in our settings.
type Tokens []knownToken

type knownToken struct {
	digest [sha256.Size]byte
	caller disputes.Caller
}

// ParseTokens reads a list such as "staff=9f86...0a08,M-4=60303...5752". The same
// name may come twice: then both tokens work, and one of them can go away later.
//
// Its errors never repeat what stands behind a name. Somebody may have put the
// token itself there, and errors end up in logs.
func ParseTokens(list string) (Tokens, error) {
	if strings.TrimSpace(list) == "" {
		return nil, errors.New("there are no tokens, so nobody could use this program; make one with: disputesd token staff")
	}
	var all Tokens
	for i, entry := range strings.Split(list, ",") {
		name, text, _ := strings.Cut(strings.TrimSpace(entry), "=")
		digest, err := hex.DecodeString(text)
		if name == "" || err != nil || len(digest) != sha256.Size {
			return nil, fmt.Errorf("token number %d in the list doesn't look like M-4=, followed by the 64 characters that disputesd token printed", i+1)
		}
		all = append(all, knownToken{[sha256.Size]byte(digest), callerNamed(name)})
	}
	return all, nil
}

// NewToken makes a token for a merchant, or for "staff". The token goes to the
// caller and is written down nowhere else. The entry goes into our list.
func NewToken(name string) (token, entry string) {
	token = rand.Text() // at least 128 random bits, so nobody can guess it
	return token, fmt.Sprintf("%s=%x", name, sha256.Sum256([]byte(token)))
}

func callerNamed(name string) disputes.Caller {
	if name == "staff" {
		return disputes.Caller{Staff: true}
	}
	return disputes.Caller{MerchantID: disputes.MerchantID(name)}
}
