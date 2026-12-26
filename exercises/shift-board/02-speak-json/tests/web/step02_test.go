package web_test

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"shiftboard/board"
	"shiftboard/web"
)

const newShift = `{"day": "Saturday", "role": "barista"}`

// call sends one request to the handler, without a network.
func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(method, path, strings.NewReader(body)))
	return res
}

// header reads a header as the client got it. One that is set after WriteHeader
// was never sent.
func header(res *httptest.ResponseRecorder, name string) string {
	return res.Result().Header.Get(name)
}

// answer describes what came back, for a failure message.
func answer(res *httptest.ResponseRecorder) string {
	body := strings.TrimSpace(res.Body.String())
	if body == "" {
		return fmt.Sprintf("%d with an empty body", res.Code)
	}
	return fmt.Sprintf("%d with the body `%s`", res.Code, body)
}

// wantError checks the status and a body such as {"error": "what was wrong"}.
func wantError(t *testing.T, sent string, res *httptest.ResponseRecorder, status int) {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); res.Code != status || err != nil || body.Error == "" {
		t.Errorf("%s answered %s; want %d with a body like `{\"error\": \"what was wrong\"}`", sent, answer(res), status)
	}
}

func TestShiftsAsJSON(t *testing.T) {
	t.Run("an empty board is an empty array and not null", func(t *testing.T) {
		res := call(web.New(board.New()), "GET", "/shifts", "")
		var got []any
		if err := json.Unmarshal(res.Body.Bytes(), &got); res.Code != 200 || err != nil || got == nil || len(got) != 0 {
			t.Errorf("GET /shifts on an empty board answered %s; want 200 with the body `[]`", answer(res))
		}
	})
	t.Run("the keys are spelled as in the task", func(t *testing.T) {
		b := board.New()
		b.Add("Saturday", "barista")
		res := call(web.New(b), "GET", "/shifts", "")
		var got []map[string]any
		err := json.Unmarshal(res.Body.Bytes(), &got)
		ok := err == nil && len(got) == 1 && got[0]["id"] == 1.0 && got[0]["day"] == "Saturday" && got[0]["role"] == "barista"
		if ok {
			for key := range got[0] {
				ok = ok && slices.Contains([]string{"id", "day", "role", "taken_by"}, key)
			}
		}
		if !ok {
			t.Errorf("GET /shifts answered %s; want `[{\"id\":1,\"day\":\"Saturday\",\"role\":\"barista\",\"taken_by\":\"\"}]`", answer(res))
		}
	})
	t.Run("a good POST adds the shift and answers 201 with it", func(t *testing.T) {
		b := board.New()
		res := call(web.New(b), "POST", "/shifts", newShift)
		var got struct {
			ID        int
			Day, Role string
		}
		err := json.Unmarshal(res.Body.Bytes(), &got)
		if res.Code != 201 || err != nil || got.ID != 1 || got.Day != "Saturday" || got.Role != "barista" {
			t.Errorf("POST /shifts answered %s; want 201 and the new shift, with id 1", answer(res))
		}
		if n := len(b.List()); n != 1 {
			t.Errorf("after one POST the board has %d shifts, want 1", n)
		}
	})
	t.Run("bad input gets 400 and says what was wrong", func(t *testing.T) {
		b := board.New()
		h := web.New(b)
		for _, body := range []string{`{"day": "Saturday"}`, `day=Saturday`, `{"day": 6, "role": "barista"}`} {
			wantError(t, "POST /shifts with the body `"+body+"`", call(h, "POST", "/shifts", body), 400)
		}
		if got := b.List(); len(got) != 0 {
			t.Errorf("bad input was put on the board anyway: %+v", got)
		}
	})
	t.Run("every answer says that it is JSON", func(t *testing.T) {
		h := web.New(board.New())
		for _, sent := range []struct{ what, method, body string }{
			{"the list", "GET", ""}, {"a new shift", "POST", newShift}, {"an error", "POST", "oops"},
		} {
			got := header(call(h, sent.method, "/shifts", sent.body), "Content-Type")
			if kind, _, _ := mime.ParseMediaType(got); kind != "application/json" {
				t.Errorf("%s was sent with the Content-Type %q, want \"application/json\"; a header must be set before the status is written", sent.what, got)
			}
		}
	})
}
