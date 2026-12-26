package web_test

import (
	"encoding/json"
	"testing"

	"shiftboard/board"
	"shiftboard/web"
)

func TestTakeOverHTTP(t *testing.T) {
	b := board.New()
	b.Add("Saturday", "barista")
	h := web.New(b)
	t.Run("a take without a name gets 400", func(t *testing.T) {
		wantError(t, "POST /shifts/1/take with the body {}", call(h, "POST", "/shifts/1/take", `{}`), 400)
	})
	t.Run("taking an open shift answers 200 with your name on it", func(t *testing.T) {
		res := call(h, "POST", "/shifts/1/take", `{"name": "Ada"}`)
		var got map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &got); res.Code != 200 || err != nil || got["id"] != 1.0 || got["taken_by"] != "Ada" {
			t.Errorf("POST /shifts/1/take with {\"name\": \"Ada\"} answered %s; want 200 and shift 1 with \"taken_by\":\"Ada\"", answer(res))
		}
	})
	t.Run("a shift that is gone gets 409", func(t *testing.T) {
		wantError(t, "Ada has shift 1, and POST /shifts/1/take from Ben", call(h, "POST", "/shifts/1/take", `{"name": "Ben"}`), 409)
	})
	t.Run("a shift that isn't there gets 404", func(t *testing.T) {
		wantError(t, "POST /shifts/7/take", call(h, "POST", "/shifts/7/take", `{"name": "Ada"}`), 404)
	})
}
