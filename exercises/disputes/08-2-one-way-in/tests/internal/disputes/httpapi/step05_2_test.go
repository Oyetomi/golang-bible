package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
)

// A failing store has the same trouble with every dispute.
type failing struct {
	disputes.Store
	err error
}

func (f failing) Get(context.Context, disputes.Caller, disputes.ID) (disputes.Dispute, error) {
	return disputes.Dispute{}, f.err
}

func TestRefuse(t *testing.T) {
	// ask reads D-17 from a service in which that fails with err. It returns the
	// answer, and what is in our log afterwards.
	ask := func(err error) (answer, string) {
		var log bytes.Buffer
		service := disputes.NewService(failing{err: err}, time.Now)
		h := httpapi.New(service, tokens(), slog.New(slog.NewTextHandler(&log, nil)))
		return call(h, "GET", "/disputes/D-17", ""), log.String()
	}
	const secret = "dial 10.0.0.7:5432: connection refused"

	t.Run("a refusal that the web layer has never heard of gets 409, its own code and its own text", func(t *testing.T) {
		got, _ := ask(&disputes.Error{Kind: disputes.KindRefused, Code: "payment_refunded", Text: "the payment was refunded"})
		got.want(t, 409, map[string]any{"code": "payment_refunded", "message": "the payment was refunded"})
	})
	t.Run("the kind of a failure decides its status, whatever its code is", func(t *testing.T) {
		for kind, status := range map[disputes.Kind]int{
			disputes.KindInvalid:   422,
			disputes.KindForbidden: 403,
			disputes.KindNotFound:  404,
			disputes.KindRefused:   409,
			disputes.KindConflict:  409,
		} {
			got, _ := ask(&disputes.Error{Kind: kind, Code: "something_new", Text: "a text for the caller"})
			if got.status != status || got.json["code"] != "something_new" {
				t.Errorf("for a failure of the kind %q, %v\nwant %d with the code \"something_new\"", kind, got, status)
			}
		}
	})
	t.Run("a merchant who meets somebody else at the same dispute gets 409 busy, and not the reason", func(t *testing.T) {
		got, _ := ask(fmt.Errorf("lock dispute D-17: %w", disputes.ErrBusy.Because(errors.New(secret))))
		got.want(t, 409, map[string]any{"code": "busy", "message": disputes.ErrBusy.Text})
	})
	t.Run("our log has one warning about that, with the call and the reason", func(t *testing.T) {
		_, log := ask(disputes.ErrBusy.Because(errors.New(secret)))
		if strings.Count(log, "\n") != 1 || !strings.Contains(log, "level=WARN") || !strings.Contains(log, "GET /disputes/D-17") || !strings.Contains(log, secret) {
			t.Errorf("somebody else was in the way because of %q, and our log says\n%swant one line of the level WARN with the call and the reason", secret, log)
		}
	})
	t.Run("no answer shows what our own layers added to an error", func(t *testing.T) {
		for _, err := range []error{disputes.ErrNotFound, disputes.ErrTooLate, disputes.ErrAlreadySent} {
			got, _ := ask(fmt.Errorf("table disputes, row 9: %w", err))
			if e, _ := errors.AsType[*disputes.Error](err); got.json["code"] != e.Code || got.json["message"] != e.Text {
				t.Errorf("the store returned the error \"table disputes, row 9: %v\", and %v\nwant the code %q and the message %q", err, got, e.Code, e.Text)
			}
		}
	})
	t.Run("our own trouble gets 500 and a number, and our log has one line with that number and everything else", func(t *testing.T) {
		got, log := ask(fmt.Errorf("get dispute D-17: %w", errors.New(secret)))
		got.wantRefusal(t, 500, "internal")
		if strings.Contains(got.raw, "10.0.0.7") {
			t.Errorf("%v\nThe caller can read the address of our database", got)
		}
		message, _ := got.json["message"].(string)
		number := message[strings.LastIndex(message, " ")+1:]
		if n := strings.Count(log, "\n"); n != 1 {
			t.Errorf("our log has %d lines about one failure; want 1:\n%s", n, log)
		}
		for _, part := range []string{number, "GET /disputes/D-17", "get dispute D-17: " + secret} {
			if !strings.Contains(log, part) {
				t.Errorf("the caller was told %q, and our log says\n%swant %q in it", message, log, part)
			}
		}
	})
	t.Run("a refusal is nobody's trouble, so it isn't in our log", func(t *testing.T) {
		for _, err := range []error{disputes.ErrTooLate, disputes.ErrAlreadySent, disputes.ErrNotFound} {
			if _, log := ask(err); log != "" {
				t.Errorf("the rules refused something with %q, and our log says\n%swant nothing there", err, log)
			}
		}
	})
	t.Run("a failure whose kind somebody forgot is our own trouble, and its text stays inside", func(t *testing.T) {
		got, log := ask(&disputes.Error{Code: "made_in_a_hurry", Text: "nobody has checked this text"})
		got.wantRefusal(t, 500, "internal")
		if strings.Contains(got.raw, "nobody has checked") || !strings.Contains(log, "nobody has checked") {
			t.Errorf("%v\nand our log says\n%swant the text of an error without a kind in our log only", got, log)
		}
	})
	t.Run("a body that can't be read is refused in our words, without the names of our Go types", func(t *testing.T) {
		for body, want := range map[string]string{
			``:                      "it is empty",
			`{"merchant_id": "M-4"`: "it isn't complete, valid JSON",
			`["M-4"]`:               "it has to be a JSON object",
			strings.Replace(newDispute, "4250", `"42.50"`, 1):             `"amount_cents" can't have this value`,
			strings.Replace(newDispute, "4250", "42.5", 1):                `"amount_cents" can't have this value`,
			strings.Replace(newDispute, "amount_cents", "amout_cents", 1): `this call doesn't know the name "amout_cents"`,
			newDispute + newDispute:                                       "there is more after the first JSON object",
			`{"merchant_id": "` + strings.Repeat("M", 1<<20) + `"}`:       "it is longer than 1 MiB",
		} {
			got := call(newDesk(), "POST", "/disputes", body)
			if want := "the body can't be read: " + want; got.status != 400 || got.json["message"] != want {
				got.sent = got.sent[:min(len(got.sent), 200)]
				t.Errorf("%v\nwant 400 with the message %q", got, want)
			}
		}
	})
}
