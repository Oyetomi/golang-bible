package notify

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

// phone stands in for a text message service. Its number for "bob" is wrong.
type phone struct{ reached []string }

func (p *phone) Send(to, text string) error {
	if to == "bob" {
		return errors.New("wrong number")
	}
	p.reached = append(p.reached, to+": "+text)
	return nil
}

func TestSendAll(t *testing.T) {
	t.Run("anything with a Send method works", func(t *testing.T) {
		p := &phone{}
		SendAll(p, []string{"ada", "eve"}, "hi")
		if want := []string{"ada: hi", "eve: hi"}; !slices.Equal(p.reached, want) {
			t.Errorf("the phone sent %q, want %q", p.reached, want)
		}
	})
	t.Run("one failure doesn't stop the rest", func(t *testing.T) {
		p := &phone{}
		if got := SendAll(p, []string{"ada", "bob", "eve"}, "hi"); got != 2 {
			t.Errorf("SendAll returned %d, want 2", got)
		}
	})
	t.Run("failed emails are not counted as sent", func(t *testing.T) {
		if got := SendAll(&EmailClient{}, []string{"ada"}, "hi"); got != 0 {
			t.Errorf("SendAll returned %d with a mail server that always fails, want 0", got)
		}
	})
	t.Run("the interface asks for exactly one method", func(t *testing.T) {
		if n := reflect.TypeFor[Sender]().NumMethod(); n != 1 {
			t.Errorf("Sender has %d methods, want 1", n)
		}
	})
}
