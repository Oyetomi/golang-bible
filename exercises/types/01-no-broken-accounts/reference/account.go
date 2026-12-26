package account

import (
	"errors"
	"fmt"
	"strings"
)

type Account struct {
	Owner string
	Cents int
}

// New builds an account, or explains why it can't.
func New(owner string, cents int) (Account, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return Account{}, errors.New("an account needs an owner")
	}
	if cents < 0 {
		return Account{}, fmt.Errorf("an account can't start at %d cents", cents)
	}
	return Account{Owner: owner, Cents: cents}, nil
}
