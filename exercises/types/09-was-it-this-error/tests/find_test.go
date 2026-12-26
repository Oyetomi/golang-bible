package find

import (
	"errors"
	"testing"
)

func TestFind(t *testing.T) {
	accounts := map[string]int{"ada": 500}
	t.Run("an existing account is found", func(t *testing.T) {
		if got, err := Find(accounts, "ada"); got != 500 || err != nil {
			t.Errorf("Find(ada) = %d, %v; want 500 and no error", got, err)
		}
	})
	_, err := Find(accounts, "eve")
	t.Run("the message names the account", func(t *testing.T) {
		if err == nil || err.Error() != "account eve: not found" {
			t.Errorf("the error is %v, want \"account eve: not found\"", err)
		}
	})
	t.Run("errors.Is recognises it", func(t *testing.T) {
		if !errors.Is(err, ErrNotFound) {
			t.Error("errors.Is(err, ErrNotFound) = false, want true")
		}
	})
	t.Run("it wraps the error instead of returning it bare", func(t *testing.T) {
		if err == ErrNotFound {
			t.Error("the bare ErrNotFound was returned, so the name of the account is lost")
		}
	})
}
