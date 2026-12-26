package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func TestContract(t *testing.T) {
	t.Run("the contract is written the way OpenAPI asks", func(t *testing.T) {
		if out, err := tool(t, "oasdiff", "validate", "--fail-on", "INFO", "--color", "never", "openapi.yaml"); err != nil {
			t.Errorf("openapi.yaml isn't right yet:\n%s", out)
		}
	})
	contract := readContract(t)
	t.Run("the evidence call has the names that the Go code will be made from", func(t *testing.T) {
		call := contract.at("paths", "/disputes/{id}/evidence", "post")
		if call.value == nil {
			t.Fatal("the contract has no POST /disputes/{id}/evidence")
		}
		if got := call.at("operationId").value; got != "sendEvidence" {
			t.Errorf("the operationId of POST /disputes/{id}/evidence is %v; want sendEvidence", got)
		}
		schema, _ := call.at("requestBody", "content", "application/json").value.(map[string]any)["schema"].(map[string]any)
		if got := schema["$ref"]; got != "#/components/schemas/Evidence" {
			t.Errorf("the schema of its body refers to %v; want #/components/schemas/Evidence", got)
		}
	})
	seen := visit(t)
	t.Run("every answer that the program gives is in the contract", func(t *testing.T) {
		once := reporter(t)
		for _, v := range seen {
			call := contract.at("paths", v.path, strings.ToLower(v.method))
			answer := call.at("responses", fmt.Sprint(v.status))
			schema := answer.at("content", "application/json", "schema")
			switch about := fmt.Sprintf("%s %s answered %d", v.method, v.path, v.status); {
			case call.value == nil:
				once("the program answers %s %s, and the contract doesn't have that call", v.method, v.path)
			case answer.value == nil:
				once("%s, and the contract doesn't have that answer", about)
			case len(v.answer) > 0 && schema.value == nil:
				once("%s with a body, and the contract has no schema for it", about)
			case len(v.answer) > 0:
				for _, problem := range schema.problems(decode(t, v.answer), "the answer", true) {
					once("%s, but by the contract %s", about, problem)
				}
			}
		}
	})
	t.Run("every code that the program sends is explained where it can come", func(t *testing.T) {
		once := reporter(t)
		for _, v := range seen {
			var refusal struct{ Code string }
			answer := contract.at("paths", v.path, strings.ToLower(v.method), "responses", fmt.Sprint(v.status))
			if v.status < 400 || answer.value == nil || json.Unmarshal(v.answer, &refusal) != nil {
				continue
			}
			if text, _ := answer.at("description").value.(string); !strings.Contains(text, refusal.Code) {
				once("%s %s can answer %d with the code %s, and the contract's description of that %[3]d doesn't mention the code", v.method, v.path, v.status, refusal.Code)
			}
		}
	})
	t.Run("the contract allows a body exactly when the program can take it", func(t *testing.T) {
		once := reporter(t)
		for _, v := range seen {
			schema := contract.at("paths", v.path, strings.ToLower(v.method), "requestBody", "content", "application/json", "schema")
			if v.body == "" || schema.value == nil {
				continue
			}
			problems := schema.problems(decode(t, []byte(v.body)), "the body", false)
			refused := v.status == http.StatusBadRequest || v.status == http.StatusUnprocessableEntity
			if refused && len(problems) == 0 {
				once("%s %s refuses the body %s with %d, and nothing in the contract forbids that body", v.method, v.path, v.body, v.status)
			}
			if !refused && len(problems) > 0 {
				once("%s %s takes the body %s, but by the contract %s", v.method, v.path, v.body, strings.Join(problems, ", and "))
			}
		}
	})
}

// reporter returns a t.Errorf that says each thing only once.
func reporter(t *testing.T) func(format string, args ...any) {
	said := map[string]bool{}
	return func(format string, args ...any) {
		t.Helper()
		if text := fmt.Sprintf(format, args...); !said[text] {
			said[text] = true
			t.Error(text)
		}
	}
}

// A visited call is one real request and the program's real answer. The path is
// written as the contract writes it.
type visited struct {
	method, path, body string
	status             int
	answer             []byte
}

// visit sends requests that together get every answer that the program can give.
func visit(t *testing.T) (all []visited) {
	t.Helper()
	const (
		open     = `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`
		evidence = `{"text":"courier record"}`
		won      = `{"outcome":"won"}`
		credit   = `{"id":"F-301","amount_cents":2000,"currency":"USD"}`
		second   = `{"opened_at":"2027-03-02T09:00:00Z"}`
	)
	now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	staff, staffEntry := httpapi.NewToken("staff")
	acme, acmeEntry := httpapi.NewToken("M-4")
	tokens, err := httpapi.ParseTokens(staffEntry + "," + acmeEntry)
	if err != nil {
		t.Fatal(err)
	}
	token := staff
	serve := func(store disputes.Store) http.Handler {
		service := disputes.NewService(store, func() time.Time { return now })
		return httpapi.New(service, tokens, slog.New(slog.DiscardHandler)) // the broken one logs a lot, as it should
	}
	working, broken, busy := serve(memstore.New()), serve(failing{err: errStore}), serve(failing{err: disputes.ErrBusy.Because(errStore)})
	send := func(h http.Handler, method, path, id, body string) {
		res := httptest.NewRecorder()
		req := httptest.NewRequest(method, strings.Replace(path, "{id}", id, 1), strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		h.ServeHTTP(res, req)
		all = append(all, visited{method, path, body, res.Code, res.Body.Bytes()})
	}
	send(working, "GET", "/healthz", "", "")
	for _, body := range []string{
		open,
		open, // D-2, for the evidence that comes too late
		strings.Replace(open, "4250", "0", 1),
		strings.Replace(open, "4250", `"42.50"`, 1),
		strings.Replace(open, "P-88", " ", 1),
		strings.Replace(open, "USD", "usd", 1),
		strings.Replace(open, "amount_cents", "amout_cents", 1),
		strings.Replace(open, "}", `,"case_opened_at":"yesterday"}`, 1),
		`{"merchant_id":"M-4"}`,
	} {
		send(working, "POST", "/disputes", "", body)
	}
	send(working, "GET", "/disputes/{id}", "D-1", "")
	send(working, "GET", "/disputes/{id}", "D-99", "")
	for _, body := range []string{`{"text":"  "}`, `{}`, `{"txet":"courier record"}`, `{"text":7}`, evidence, evidence} {
		send(working, "POST", "/disputes/{id}/evidence", "D-1", body)
	}
	send(working, "GET", "/disputes/{id}", "D-1", "")
	send(working, "POST", "/disputes/{id}/evidence", "D-99", evidence)
	for _, body := range []string{
		credit,
		credit, // the same once more
		strings.Replace(credit, "2000", "1000", 1),
		`{"id":"F-302","amount_cents":3000,"currency":"USD"}`,
		`{"id":"F-302","amount_cents":1000,"currency":"EUR"}`,
		`{"id":"F-302","amount_cents":1000,"currency":"USD","seen_version":1}`,
		`{"id":"F-302","amount_cents":1000,"currency":"USD","seen_version":3}`,
		`{"id":" ","amount_cents":1000,"currency":"USD"}`,
		`{"id":"F-303","amount_cents":0,"currency":"USD"}`,
		`{"id":"F-303","amount_cents":1000,"currency":"usd"}`,
		`{"id":"F-303","amount_cents":"10.00","currency":"USD"}`,
		`{"id":"F-303","amount_cents":1000,"currency":"USD","version":4}`,
		`{"amount_cents":1000}`,
	} {
		send(working, "POST", "/disputes/{id}/early-credits", "D-1", body)
	}
	send(working, "POST", "/disputes/{id}/accept", "D-1", "") // it has evidence
	send(working, "POST", "/disputes", "", open)              // D-3, for the merchant who gives up
	send(working, "POST", "/disputes/{id}/accept", "D-3", "")
	send(working, "POST", "/disputes/{id}/accept", "D-3", "")
	send(working, "POST", "/disputes/{id}/evidence", "D-3", evidence)
	send(working, "POST", "/disputes/{id}/early-credits", "D-3", credit)
	send(working, "POST", "/disputes/{id}/accept", "D-99", "")
	send(working, "POST", "/disputes/{id}/early-credits", "D-99", credit)
	send(working, "POST", "/disputes/{id}/outcome", "D-2", won) // it still waits for evidence
	for _, body := range []string{`{"outcome":"accepted"}`, `{}`, `{"outcome":7}`, won, `{"outcome":"lost"}`} {
		send(working, "POST", "/disputes/{id}/outcome", "D-1", body)
	}
	send(working, "GET", "/disputes/{id}", "D-1", "")
	send(working, "POST", "/disputes/{id}/evidence", "D-1", evidence) // it was won
	send(working, "POST", "/disputes/{id}/second-round", "D-2", second)
	send(working, "POST", "/disputes/{id}/second-round", "D-3", second)
	send(working, "POST", "/disputes/{id}/second-round", "D-99", second)
	send(working, "POST", "/disputes/{id}/early-credits", "D-1", strings.Replace(credit, "F-301", "F-303", 1))
	send(working, "POST", "/disputes/{id}/accept", "D-1", "")
	send(working, "POST", "/disputes/{id}/outcome", "D-3", won) // the merchant gave up
	send(working, "POST", "/disputes/{id}/outcome", "D-99", won)
	now = now.AddDate(0, 0, 1)
	for _, body := range []string{`{}`, `{"opened_at":7}`, `{"opened_at":"yesterday"}`, `{"opened_at":"2027-03-02T09:00:00Z","round":2}`, second, second} {
		send(working, "POST", "/disputes/{id}/second-round", "D-1", body)
	}
	send(working, "GET", "/disputes/{id}", "D-1", "") // with a first round
	send(working, "POST", "/disputes/{id}/evidence", "D-1", evidence)
	send(working, "POST", "/disputes/{id}/outcome", "D-1", won)
	send(working, "POST", "/disputes/{id}/second-round", "D-1", strings.Replace(second, "02T09", "02T08", 1)) // a third one
	now = now.Add(disputes.EvidenceWindow)
	send(working, "POST", "/disputes/{id}/evidence", "D-2", evidence)
	send(broken, "POST", "/disputes", "", open)
	send(broken, "GET", "/disputes/{id}", "D-1", "")
	send(broken, "POST", "/disputes/{id}/evidence", "D-1", evidence)
	send(broken, "POST", "/disputes/{id}/accept", "D-1", "")
	send(broken, "POST", "/disputes/{id}/outcome", "D-1", won)
	send(broken, "POST", "/disputes/{id}/early-credits", "D-1", credit)
	send(broken, "POST", "/disputes/{id}/second-round", "D-1", second)
	send(busy, "POST", "/disputes/{id}/evidence", "D-1", evidence)
	send(busy, "POST", "/disputes/{id}/accept", "D-1", "")
	send(busy, "POST", "/disputes/{id}/outcome", "D-1", won)
	send(busy, "POST", "/disputes/{id}/early-credits", "D-1", credit)
	send(busy, "POST", "/disputes/{id}/second-round", "D-1", second)
	token = acme
	send(working, "POST", "/disputes", "", open) // only staff can
	send(working, "POST", "/disputes/{id}/outcome", "D-2", won)
	send(working, "POST", "/disputes/{id}/early-credits", "D-2", credit)
	send(working, "POST", "/disputes/{id}/second-round", "D-1", second)
	send(working, "GET", "/disputes/{id}", "D-1", "") // without finance's numbers
	token = "nobody's"
	send(working, "POST", "/disputes", "", open)
	send(working, "GET", "/disputes/{id}", "D-1", "")
	send(working, "POST", "/disputes/{id}/evidence", "D-1", evidence)
	send(working, "POST", "/disputes/{id}/accept", "D-1", "")
	send(working, "POST", "/disputes/{id}/outcome", "D-1", won)
	send(working, "POST", "/disputes/{id}/early-credits", "D-1", credit)
	send(working, "POST", "/disputes/{id}/second-round", "D-1", second)
	return all
}

// A failing store returns the same error from every method.
type failing struct {
	disputes.Store
	err error
}

var errStore = errors.New("the store in this test always fails")

func (f failing) Add(context.Context, disputes.Dispute) (disputes.Dispute, error) {
	return disputes.Dispute{}, f.err
}

func (f failing) Get(context.Context, disputes.Caller, disputes.ID) (disputes.Dispute, error) {
	return disputes.Dispute{}, f.err
}

func (f failing) Update(context.Context, disputes.Caller, disputes.ID, func(*disputes.Dispute) error) (disputes.Dispute, error) {
	return disputes.Dispute{}, f.err
}

// tool runs one of the tools in tools.mod and returns what it printed. The go
// command downloads and builds a tool the first time, and keeps it.
func tool(t *testing.T, name string, args ...string) (string, error) {
	t.Helper()
	// go test repeats an old result until a file changes that the test itself has
	// opened. The tool opens these files, so open them here as well.
	for _, arg := range append(args, "../tools.mod") {
		_, _ = os.ReadFile(arg)
	}
	run := func(name string, args ...string) (string, error) {
		var out, trouble bytes.Buffer
		cmd := exec.CommandContext(t.Context(), name, args...)
		cmd.Stdout, cmd.Stderr = &out, &trouble
		if err := cmd.Run(); err != nil {
			return out.String() + trouble.String(), err
		}
		return out.String(), nil
	}
	path, err := run("go", "tool", "-n", "-modfile=../tools.mod", name)
	if err != nil {
		t.Fatalf("%s can't be built. The first time it is downloaded, and that needs a network.\n%s", name, path)
	}
	return run(strings.TrimSpace(path), args...)
}

// A node is one place in the contract.
type node struct{ root, value any }

func readContract(t *testing.T) node {
	t.Helper()
	out, err := tool(t, "oasdiff", "flatten", "--format", "json", "openapi.yaml")
	if err != nil {
		t.Fatalf("openapi.yaml can't be read:\n%s", out)
	}
	root := decode(t, []byte(out))
	return node{root, root}
}

func decode(t *testing.T, data []byte) (value any) {
	t.Helper()
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("%s isn't JSON: %v", data, err)
	}
	return value
}

// at walks down from n, one name at a time, and follows each $ref. Its value is
// nil when there is no such place.
func (n node) at(names ...string) node {
	for _, name := range names {
		here, _ := n.value.(map[string]any)
		n.value = here[name]
		if next, ok := n.value.(map[string]any); ok && next["$ref"] != nil {
			path := strings.TrimPrefix(next["$ref"].(string), "#/")
			n.value = node{n.root, n.root}.at(strings.Split(path, "/")...).value
		}
	}
	return n
}

// problems lists where value breaks the schema n. It knows the few keywords that
// our contract uses. The schema of an answer may leave names out, because
// callers ignore them. We don't let that happen to ourselves: with strict, each
// name has to be there.
func (n node) problems(value any, what string, strict bool) (all []string) {
	bad := func(format string, args ...any) { all = append(all, what+" "+fmt.Sprintf(format, args...)) }
	limit := func(name string) (float64, bool) { f, ok := n.at(name).value.(float64); return f, ok }
	switch v := value.(type) {
	case map[string]any:
		if n.at("type").value != "object" {
			bad("can't be an object")
			return all
		}
		required, _ := n.at("required").value.([]any)
		for _, name := range required {
			if _, there := v[name.(string)]; !there {
				bad("needs the name %q", name)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(v)) {
			property := n.at("properties", name)
			switch {
			case property.value != nil:
				all = append(all, property.problems(v[name], name, strict)...)
			case strict:
				bad("has no name %q", name)
			case n.at("additionalProperties").value == false:
				bad("can't have the name %q", name)
			}
		}
	case []any:
		if n.at("type").value != "array" {
			bad("can't be a list")
			return all
		}
		for i, item := range v {
			all = append(all, n.at("items").problems(item, fmt.Sprintf("%s[%d]", what, i), strict)...)
		}
	case string:
		if n.at("type").value != "string" {
			bad("can't be a text")
			return all
		}
		if pattern, ok := n.at("pattern").value.(string); ok && !regexp.MustCompile(pattern).MatchString(v) {
			bad("doesn't fit the pattern %s", pattern)
		}
		if least, ok := limit("minLength"); ok && len([]rune(v)) < int(least) {
			bad("is shorter than %v characters", least)
		}
		if _, err := time.Parse(time.RFC3339, v); err != nil && n.at("format").value == "date-time" {
			bad("isn't a time such as 2027-03-01T09:00:00Z")
		}
	case float64:
		if kind := n.at("type").value; kind != "number" && (kind != "integer" || v != math.Trunc(v)) {
			bad("can't be the number %v", v)
		}
		if least, ok := limit("minimum"); ok && v < least {
			bad("is below %v", least)
		}
	default:
		bad("can't be %v", v)
	}
	return all
}
