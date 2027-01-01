package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWorklistAPI(t *testing.T) {
	t.Run("GET /disputes without a token returns 401 unauthenticated", func(t *testing.T) {
		d := newDesk()
		got := callWith(d, http.Header{}, "GET", "/disputes", "")
		got.wantRefusal(t, 401, "unauthenticated")
		if got.header.Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("WWW-Authenticate = %q; want Bearer", got.header.Get("WWW-Authenticate"))
		}
		// Even with an unreadable query param, unauthenticated callers still get 401.
		callWith(d, http.Header{}, "GET", "/disputes?limit=abc", "").wantRefusal(t, 401, "unauthenticated")
	})

	t.Run("an empty worklist returns an empty JSON array, never null", func(t *testing.T) {
		d := newDesk()
		got := call(d, "GET", "/disputes", "")
		if got.status != 200 {
			t.Fatalf("%v; want 200", got)
		}
		if strings.Contains(got.raw, `"items":null`) || !strings.Contains(got.raw, `"items":[]`) {
			t.Errorf("empty worklist body = %s; want {\"items\":[]}", got.raw)
		}
	})

	t.Run("malformed query parameters return JSON 400 bad_query, not plain text", func(t *testing.T) {
		d := newDesk()
		got := call(d, "GET", "/disputes?limit=abc", "")
		got.wantRefusal(t, 400, "bad_query")
	})

	t.Run("invalid status, sort, limit or cursor return 422 validation_failed", func(t *testing.T) {
		d := newDesk()
		call(d, "GET", "/disputes?status=flying", "").wantRefusal(t, 422, "validation_failed", "status")
		call(d, "GET", "/disputes?sort=random", "").wantRefusal(t, 422, "validation_failed", "sort")
		call(d, "GET", "/disputes?limit=500", "").wantRefusal(t, 422, "validation_failed", "limit")
		call(d, "GET", "/disputes?cursor=bad", "").wantRefusal(t, 422, "validation_failed", "cursor")
	})

	t.Run("merchants see only their own disputes and pagination follows next_cursor", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute) // D-1 (M-4)
		d.now = d.now.Add(time.Hour)
		call(d, "POST", "/disputes", strings.Replace(newDispute, "M-4", "M-9", 1)) // D-2 (M-9)
		d.now = d.now.Add(time.Hour)
		call(d, "POST", "/disputes", strings.Replace(newDispute, "P-88", "P-89", 1)) // D-3 (M-4)

		// M-9 asking for merchant_id=M-4 must still see only D-2.
		harbourRes := callWith(d, bearer(harbourToken), "GET", "/disputes?merchant_id=M-4", "")
		if harbourRes.status != 200 {
			t.Fatalf("%v; want 200", harbourRes)
		}
		var page struct {
			Items []struct {
				ID         string `json:"id"`
				MerchantID string `json:"merchant_id"`
			} `json:"items"`
			NextCursor string `json:"next_cursor"`
		}
		if err := json.Unmarshal([]byte(harbourRes.raw), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 1 || page.Items[0].ID != "D-2" || page.Items[0].MerchantID != "M-9" {
			t.Errorf("M-9 asking for M-4 saw %+v; want only D-2 (M-9)", page.Items)
		}

		// Staff paginating with limit=2 gets D-1, D-2 and next_cursor, then D-3.
		p1 := call(d, "GET", "/disputes?limit=2", "")
		page.Items, page.NextCursor = nil, ""
		if err := json.Unmarshal([]byte(p1.raw), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 2 || page.Items[0].ID != "D-1" || page.Items[1].ID != "D-2" || page.NextCursor == "" {
			t.Fatalf("page 1 = %s; want D-1, D-2 and a next_cursor", p1.raw)
		}

		p2 := call(d, "GET", "/disputes?limit=2&cursor="+page.NextCursor, "")
		page.Items, page.NextCursor = nil, ""
		if err := json.Unmarshal([]byte(p2.raw), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 1 || page.Items[0].ID != "D-3" || page.NextCursor != "" {
			t.Errorf("page 2 = %s; want [D-3] and empty next_cursor", p2.raw)
		}
	})
}
