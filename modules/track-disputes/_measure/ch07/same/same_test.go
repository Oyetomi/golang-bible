// Package same holds the one test that both versions of the templates have to
// pass. It knows nothing about their code: it only sends requests.
package same

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"measure/layered"
	"measure/plain"
)

var versions = []struct {
	name string
	new  func() http.Handler
}{
	{"plain", plain.New},
	{"layered", layered.New},
}

// A caller sends requests to one version over real HTTP.
type caller struct {
	t   *testing.T
	url string
}

// each runs check against a fresh server of each version.
func each(t *testing.T, check func(c caller)) {
	for _, v := range versions {
		t.Run(v.name, func(t *testing.T) {
			srv := httptest.NewServer(v.new())
			defer srv.Close()
			check(caller{t, srv.URL})
		})
	}
}

// want sends a request and compares the whole answer.
func (c caller) want(method, path, body string, status int, answer string) {
	c.t.Helper()
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.url+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if g := strings.TrimSpace(string(got)); res.StatusCode != status || g != answer {
		c.t.Errorf("%s %s %s\n got %d %s\nwant %d %s", method, path, body, res.StatusCode, g, status, answer)
	}
	if len(got) > 0 && (res.Header.Get("Content-Type") != "application/json" || !json.Valid(got)) {
		c.t.Errorf("%s %s: the answer isn't JSON", method, path)
	}
}

const (
	delivered = `{"title":"Delivery confirmed","text":"Delivered on [delivered_on] to [address]."}`
	twoOrders = `{"title":"Two orders","text":"[merchant] sent two separate orders."}`
	notFound  = `{"code":"not_found","message":"there is no template with this id"}`
)

func TestSame(t *testing.T) {
	each(t, func(c caller) {
		// An empty list is a list.
		c.want("GET", "/templates", "", 200, `[]`)

		// Create two, and read them back.
		c.want("POST", "/templates", delivered, 201,
			`{"id":"T-1","title":"Delivery confirmed","text":"Delivered on [delivered_on] to [address]."}`)
		c.want("POST", "/templates", twoOrders, 201,
			`{"id":"T-2","title":"Two orders","text":"[merchant] sent two separate orders."}`)
		c.want("GET", "/templates/T-2", "", 200,
			`{"id":"T-2","title":"Two orders","text":"[merchant] sent two separate orders."}`)

		// Change one. The other stays, and so does the order.
		c.want("PUT", "/templates/T-1", `{"title":"Delivered","text":"Signed for on [delivered_on]."}`, 200,
			`{"id":"T-1","title":"Delivered","text":"Signed for on [delivered_on]."}`)
		c.want("GET", "/templates", "", 200,
			`[{"id":"T-1","title":"Delivered","text":"Signed for on [delivered_on]."},`+
				`{"id":"T-2","title":"Two orders","text":"[merchant] sent two separate orders."}]`)

		// The address says which template is meant, not the body.
		c.want("PUT", "/templates/T-1", `{"id":"T-2","title":"Delivered","text":"Signed for."}`, 200,
			`{"id":"T-1","title":"Delivered","text":"Signed for."}`)
		c.want("POST", "/templates", `{"id":"T-1","title":"Refunded","text":"We paid back [amount]."}`, 201,
			`{"id":"T-3","title":"Refunded","text":"We paid back [amount]."}`)

		// A refusal names every problem and changes nothing.
		const bad = `{"title":" ","text":"Sent on [delivrd_on] to [adress]."}`
		const problems = `{"code":"validation_failed","message":"some fields are not valid","fields":[` +
			`{"field":"title","message":"is missing"},` +
			`{"field":"text","message":"has a gap that nobody can fill: [delivrd_on]"},` +
			`{"field":"text","message":"has a gap that nobody can fill: [adress]"}]}`
		c.want("POST", "/templates", bad, 422, problems)
		c.want("PUT", "/templates/T-1", bad, 422, problems)
		c.want("GET", "/templates/T-1", "", 200, `{"id":"T-1","title":"Delivered","text":"Signed for."}`)
		c.want("POST", "/templates", `{"title":"x","text":""}`, 422,
			`{"code":"validation_failed","message":"some fields are not valid","fields":[{"field":"text","message":"is missing"}]}`)
		c.want("POST", "/templates", `{"titel":"x"}`, 400, `{"code":"bad_json","message":"the body can't be read"}`)
		c.want("PUT", "/templates/T-1", `{`, 400, `{"code":"bad_json","message":"the body can't be read"}`)

		// Remove one. Its id is never used again.
		c.want("DELETE", "/templates/T-3", "", 204, "")
		c.want("DELETE", "/templates/T-3", "", 404, notFound)
		c.want("GET", "/templates/T-3", "", 404, notFound)
		c.want("PUT", "/templates/T-3", delivered, 404, notFound)
		c.want("PUT", "/templates/T-3", bad, 404, notFound)
		c.want("POST", "/templates", delivered, 201,
			`{"id":"T-4","title":"Delivery confirmed","text":"Delivered on [delivered_on] to [address]."}`)
	})
}
