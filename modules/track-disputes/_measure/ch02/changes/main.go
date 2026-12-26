// Changes makes small edits to the contract, one at a time, and asks oasdiff
// whether callers of the old contract would break. Where it makes sense, the
// same edit is made in a request and in an answer.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// An edit replaces the first old text after the line that starts a schema.
type edit struct{ schema, old, new string }

const (
	request  = "\n    NewDispute:\n"
	answer   = "\n    Dispute:\n"
	evidence = "\n    Evidence:\n"
	paths    = "\npaths:\n"
)

// A change goes from one contract to another. before prepares both of them.
type change struct {
	title         string
	before, after []edit
}

const (
	note     = "        note:\n          type: string\n"
	reasonIn = "        reason:\n          description: Why the cardholder objects. Not only spaces.\n          type: string\n          pattern: '\\S'\n          examples: [goods_not_received]\n"
	reason   = "        reason:\n          description: Why the cardholder objects.\n          type: string\n          examples: [goods_not_received]\n          x-order: 6\n"
	number   = "type: integer\n          format: int64\n"
	currency = "examples: [USD]\n"
	twoCodes = "enum: [USD, EUR]\n"
)

var changes = []change{
	{"a description is reworded", nil, []edit{{answer, "Evidence counts only before", "We take evidence only before"}}},

	{"request: a new optional name", nil, []edit{{request, reasonIn, reasonIn + note}}},
	{"answer:  a new optional name", nil, []edit{{answer, reason, reason + note}}},
	{"request: a new required name", nil, []edit{{request, reasonIn, reasonIn + note}, {request, "currency, reason]", "currency, reason, note]"}}},
	{"answer:  a new required name", nil, []edit{{answer, reason, reason + note}, {answer, "        - reason\n", "        - reason\n        - note\n"}}},

	{"request: a name goes away", nil, []edit{{request, reasonIn, ""}, {request, "currency, reason]", "currency]"}}},
	{"answer:  a name goes away", nil, []edit{{answer, reason, ""}, {answer, "        - reason\n", ""}}},

	{"request: required becomes optional", nil, []edit{{request, "currency, reason]", "currency]"}}},
	{"answer:  required becomes optional", nil, []edit{{answer, "        - reason\n", ""}}},
	{"request: optional becomes required", []edit{{request, "currency, reason]", "currency]"}}, []edit{{request, "currency]", "currency, reason]"}}},
	{"answer:  optional becomes required", nil, []edit{{answer, "        - evidence_due_at\n", "        - evidence_due_at\n        - evidence\n"}}},

	{"request: the lowest amount goes up", nil, []edit{{request, "minimum: 1\n", "minimum: 100\n"}}},
	{"answer:  the lowest amount goes up", []edit{{answer, number, number + "          minimum: 1\n"}}, []edit{{answer, "minimum: 1\n", "minimum: 100\n"}}},
	{"request: the lowest amount goes down", nil, []edit{{request, "minimum: 1\n", "minimum: 0\n"}}},
	{"answer:  the lowest amount goes down", []edit{{answer, number, number + "          minimum: 1\n"}}, []edit{{answer, "minimum: 1\n", "minimum: 0\n"}}},

	{"request: a number becomes a text", nil, []edit{{request, number + "          minimum: 1\n", "type: string\n"}}},
	{"answer:  a number becomes a text", nil, []edit{{answer, number, "type: string\n"}}},

	{"request: a fixed list gets one more", []edit{{request, currency, twoCodes}}, []edit{{request, twoCodes, "enum: [USD, EUR, NGN]\n"}}},
	{"answer:  a fixed list gets one more", []edit{{answer, currency, twoCodes}}, []edit{{answer, twoCodes, "enum: [USD, EUR, NGN]\n"}}},

	{"evidence of at least 20 characters", nil, []edit{{evidence, "type: string\n", "type: string\n          minLength: 20\n"}}},
	{"a new call", nil, []edit{{paths, "  /healthz:\n", "  /readyz:\n    get:\n      operationId: ready\n      responses:\n        '200':\n          description: It is ready.\n  /healthz:\n"}}},
	{"every call asks who you are", nil, []edit{{"\nservers:\n", "\npaths:\n", "\nsecurity:\n  - token: []\npaths:\n"}, {"\ncomponents:\n", "  parameters:\n", "  securitySchemes:\n    token:\n      type: http\n      scheme: bearer\n  parameters:\n"}}},
	{"a call goes away", nil, []edit{{paths, "  /healthz:\n    get:\n      operationId: health\n      summary: Ask whether the program is alive\n      responses:\n        '200':\n          description: It is. The body is empty.\n", ""}}},
}

func main() {
	log.SetFlags(0)
	data, err := os.ReadFile("api/openapi.yaml")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%-38s %s\n", "change", "oasdiff")
	for _, c := range changes {
		before := apply(c.title, string(data), c.before)
		found := compare(before, apply(c.title, before, c.after))
		verdict := "fine"
		if len(found) > 0 {
			verdict = "BREAKS: " + found[0]
		}
		fmt.Printf("%-38s %s\n", c.title, verdict)
	}
}

func apply(title, contract string, edits []edit) string {
	for _, e := range edits {
		start, rest, ok := strings.Cut(contract, e.schema)
		if !ok || !strings.Contains(rest, e.old) {
			log.Fatalf("%s: the contract has no %q after %q", title, e.old, e.schema)
		}
		contract = start + e.schema + strings.Replace(rest, e.old, e.new, 1)
	}
	return contract
}

func compare(before, after string) (found []string) {
	dir, err := os.MkdirTemp("", "changes-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	files := []string{filepath.Join(dir, "before.yaml"), filepath.Join(dir, "after.yaml")}
	for i, text := range []string{before, after} {
		if err := os.WriteFile(files[i], []byte(text), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	out, err := exec.Command("go", "tool", "-modfile=tools.mod", "oasdiff", "breaking", "--format", "json", files[0], files[1]).CombinedOutput()
	var changes []struct{ Text string }
	if err != nil || json.Unmarshal(out, &changes) != nil {
		log.Fatalf("oasdiff: %v\n%s", err, out)
	}
	for _, c := range changes {
		found = append(found, c.Text)
	}
	return found
}
