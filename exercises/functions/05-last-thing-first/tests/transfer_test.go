package transfer

import (
	"errors"
	"slices"
	"testing"
)

type vault struct {
	log      []string
	stuck    string // this account can't be locked
	moveFail bool
}

func (v *vault) Lock(a string) error {
	if a == v.stuck {
		return errors.New(a + " is stuck")
	}
	v.log = append(v.log, "lock "+a)
	return nil
}
func (v *vault) Unlock(a string) { v.log = append(v.log, "unlock "+a) }
func (v *vault) Move(from, to string) error {
	v.log = append(v.log, "move")
	if v.moveFail {
		return errors.New("move failed")
	}
	return nil
}

func TestTransfer(t *testing.T) {
	cases := []struct {
		name    string
		vault   vault
		wantErr bool
		want    []string
	}{
		{"locks are released in the opposite order", vault{}, false, []string{"lock a", "lock b", "move", "unlock b", "unlock a"}},
		{"a failed move still releases both", vault{moveFail: true}, true, []string{"lock a", "lock b", "move", "unlock b", "unlock a"}},
		{"only the lock you hold is released", vault{stuck: "b"}, true, []string{"lock a", "unlock a"}},
		{"with no lock there is nothing to release", vault{stuck: "a"}, true, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Transfer(&c.vault, "a", "b")
			if (err != nil) != c.wantErr {
				t.Errorf("Transfer returned %v", err)
			}
			if !slices.Equal(c.vault.log, c.want) {
				t.Errorf("the log is %q, want %q", c.vault.log, c.want)
			}
		})
	}
}
