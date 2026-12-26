// Rename changes the name amount_cents in every place where a programmer could
// change it, one place at a time, and records who notices.
//
// Each change is made in a fresh copy of the program. Then the copy is built,
// its contract is compared with the released one, and its tests run. A caller
// that was written before the change says whether it still works.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A change is one way to rename.
type change struct {
	where string
	make  func(copy) error
}

// The paths that both designs have.
const (
	rules     = "internal/disputes/dispute.go"
	httpTests = "internal/disputes/httpapi/step03_test.go"
	runTests  = "cmd/disputesd/step04_test.go"
)

var before = []change{
	{"the Go field, in the struct only", func(c copy) error {
		return c.replace(rules, "\tAmountCents   int64 ", "\tAmountMinor   int64 ")
	}},
	{"the Go field, with the editor's rename", func(c copy) error {
		return c.everywhere("AmountCents", "AmountMinor")
	}},
	{"the JSON name in the answer", func(c copy) error {
		return c.replace(rules, "AmountCents   int64     `json:\"amount_cents\"`", "AmountCents   int64     `json:\"amount_minor\"`")
	}},
	{"the JSON name in the request", func(c copy) error {
		return c.replace(rules, "AmountCents int64  `json:\"amount_cents\"`", "AmountCents int64  `json:\"amount_minor\"`")
	}},
	{"both JSON names, when the tests use the struct", func(c copy) error {
		return errors(
			c.write(httpTests, structTest),
			c.replace(runTests, "const newDispute =", "const _ ="),
			c.write("cmd/disputesd/struct_test.go", structBody),
			c.replace(rules, "`json:\"amount_cents\"`", "`json:\"amount_minor\"`"),
		)
	}},
	{"the name in the rule's error", func(c copy) error {
		return c.replace(rules, `Field: "amount_cents"`, `Field: "amount_minor"`)
	}},
	{"everywhere, by search and replace, tests too", func(c copy) error {
		return c.everywhere("amount_cents", "amount_minor", "AmountCents", "AmountMinor")
	}},
}

var after = []change{
	{"the Go field, in the struct only", func(c copy) error {
		return c.replace(rules, "\tAmountCents   int64\n", "\tAmountMinor   int64\n")
	}},
	{"the Go field, with the editor's rename", func(c copy) error {
		// The editor renames the field of the rules' type and leaves the contract's.
		mapping := "internal/disputes/httpapi/mapping.go"
		return errors(
			c.replace(rules, "AmountCents", "AmountMinor"),
			c.replace("internal/disputes/step01_test.go", "AmountCents", "AmountMinor"),
			c.replace(mapping, "AmountCents: in.AmountCents", "AmountMinor: in.AmountCents"),
			c.replace(mapping, "d.AmountCents", "d.AmountMinor"),
		)
	}},
	{"the contract, and nothing else", func(c copy) error {
		return c.contract("    Dispute:\n")
	}},
	{"the contract's answer, then go generate", func(c copy) error {
		return errors(c.contract("    Dispute:\n"), c.generate())
	}},
	{"the contract's request, then go generate", func(c copy) error {
		return errors(c.contract("    NewDispute:\n"), c.generate())
	}},
	{"the generated file, by hand", func(c copy) error {
		return c.replace("api/api.gen.go", "`json:\"amount_cents\"`", "`json:\"amount_minor\"`")
	}},
	{"the name in the rule's error", func(c copy) error {
		return c.replace(rules, `Field: "amount_cents"`, `Field: "amount_minor"`)
	}},
	{"everywhere, by search and replace, tests too", func(c copy) error {
		return errors(c.everywhere("amount_cents", "amount_minor", "AmountCents", "AmountMinor"), c.generate())
	}},
	{"the same, and the released copy as well", func(c copy) error {
		return errors(
			c.everywhere("amount_cents", "amount_minor", "AmountCents", "AmountMinor"), c.generate(),
			c.replace("api/released.yaml", "amount_cents", "amount_minor"),
		)
	}},
}

func main() {
	old := flag.String("before", "", "the program at the end of chapter 1")
	flag.Parse()
	log.SetFlags(0)
	fmt.Println("compiler  go build ./...")
	fmt.Println("contract  oasdiff compares the contract with the released one")
	fmt.Println("tests     go test ./... without that comparison")
	fmt.Println("caller    a program written before the change")
	silentBefore := measure("the design of chapter 1: the API is the Go struct", *old, before)
	silentAfter := measure("the design of this chapter: the contract comes first", ".", after)
	fmt.Printf("\nThe caller breaks and nobody noticed: %d of %d changes before, %d of %d after.\n",
		silentBefore, len(before), silentAfter, len(after))
}

// measure makes each change in a copy of dir and prints who noticed.
func measure(title, dir string, changes []change) (silent int) {
	// Without a change, nobody has anything to say.
	changes = append([]change{{"nothing at all", func(copy) error { return nil }}}, changes...)
	fmt.Printf("\n%s\n\n%-50s %-9s %-9s %-9s %s\n", title, "renamed", "compiler", "contract", "tests", "caller")
	var details strings.Builder
	for _, ch := range changes {
		tmp, err := os.MkdirTemp("", "rename-")
		if err != nil {
			log.Fatal(err)
		}
		c := copy(tmp)
		if err := errors(c.from(dir), ch.make(c)); err != nil {
			log.Fatalf("%s: %v", ch.where, err)
		}
		r := c.check()
		os.RemoveAll(tmp)
		if r.caller == "breaks" && !noticed(r.compiler) && !noticed(r.contract) && !noticed(r.tests) {
			silent++
		}
		fmt.Printf("%-50s %-9s %-9s %-9s %s\n", ch.where, said(r.compiler), said(r.contract), said(r.tests), r.caller)
		if noticed(r.compiler) || noticed(r.contract) || noticed(r.tests) {
			fmt.Fprintf(&details, "\n%s\n%s%s%s", ch.where, lines("compiler", r.compiler), lines("contract", r.contract), lines("tests", r.tests))
		}
	}
	fmt.Printf("\nwhat they said\n%s", details.String())
	return silent
}

// noticed says whether a checker had something to say about the change.
func noticed(text string) bool { return text != "" && text != notRun && text != noCheck }

func said(text string) string {
	switch {
	case text == "":
		return "-"
	case noticed(text):
		return "notices"
	}
	return text
}

func lines(who, text string) (all string) {
	if !noticed(text) {
		return ""
	}
	for line := range strings.Lines(text) {
		all += fmt.Sprintf("  %-9s %s\n", who, strings.TrimSpace(line))
	}
	return all
}

// A copy is a folder with a copy of one program.
type copy string

func (c copy) path(name string) string { return filepath.Join(string(c), name) }

// from copies the program in dir, without the measurements.
func (c copy) from(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name == "measure" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return c.write(name, string(data))
	})
}

func (c copy) write(name, text string) error {
	if err := os.MkdirAll(filepath.Dir(c.path(name)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(c.path(name), []byte(text), 0o644)
}

// replace changes one file. Finding nothing to change is an error, because then
// the measurement would be about nothing.
func (c copy) replace(name string, pairs ...string) error {
	data, err := os.ReadFile(c.path(name))
	if err != nil {
		return err
	}
	text := strings.NewReplacer(pairs...).Replace(string(data))
	if text == string(data) {
		return fmt.Errorf("%s has nothing like %q", name, pairs[0])
	}
	return c.write(name, text)
}

// everywhere changes all Go files and the contract, but not the released copy.
func (c copy) everywhere(pairs ...string) error {
	return filepath.WalkDir(string(c), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == "released.yaml" || !slices.Contains([]string{".go", ".yaml"}, filepath.Ext(path)) {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(path, []byte(strings.NewReplacer(pairs...).Replace(string(data))), 0o644)
	})
}

// contract renames the field in one schema of the contract.
func (c copy) contract(schema string) error {
	data, err := os.ReadFile(c.path("api/openapi.yaml"))
	if err != nil {
		return err
	}
	start, rest, found := strings.Cut(string(data), schema)
	if !found {
		return fmt.Errorf("the contract has no %q", schema)
	}
	end := regexp.MustCompile(`(?m)^    \w+:$`).FindStringIndex(rest) // the next schema
	inside := strings.ReplaceAll(rest[:end[0]], "amount_cents", "amount_minor")
	return c.write("api/openapi.yaml", start+schema+inside+rest[end[0]:])
}

func (c copy) generate() error {
	out, err := c.run("go", "generate", "./api")
	if err != nil {
		return fmt.Errorf("go generate: %w\n%s", err, out)
	}
	return nil
}

func (c copy) run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = string(c)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const (
	notRun  = "not run"
	noCheck = "none"
)

// A result has the words of each checker, and "" for one that said nothing.
type result struct{ compiler, contract, tests, caller string }

func (c copy) check() (r result) {
	if out, err := c.run("go", "build", "./..."); err != nil {
		r.compiler = regexp.MustCompile(`(?m)^(#|go: ).*\n`).ReplaceAllString(out, "")
	}
	r.contract = c.compare()
	if r.compiler != "" {
		r.tests, r.caller = notRun, "can't ship"
		return r
	}
	if out, err := c.run("go", "test", "-count=1", "-skip", "^TestReleased$", "./..."); err != nil {
		failed := regexp.MustCompile(`(?m)^    --- FAIL: (\S+)`).FindAllStringSubmatch(out, -1)
		for _, f := range failed {
			r.tests += strings.ReplaceAll(f[1], "_", " ") + "\n"
		}
		if len(failed) == 0 {
			log.Fatalf("go test failed, and not because of a rule:\n%s", out)
		}
	}
	r.caller = "works"
	if err := c.write("oldcaller/oldcaller_test.go", oldCaller); err != nil {
		log.Fatal(err)
	}
	if out, err := c.run("go", "test", "-count=1", "./oldcaller"); err != nil {
		if !strings.Contains(out, "OLD CALLER") {
			log.Fatalf("the old caller didn't run:\n%s", out)
		}
		r.caller = "breaks"
	}
	return r
}

// compare lists what a caller of the released contract would lose.
func (c copy) compare() string {
	if _, err := os.Stat(c.path("api/released.yaml")); err != nil {
		return noCheck
	}
	out, err := c.run("go", "tool", "-modfile=tools.mod", "oasdiff", "breaking", "--format", "json", "api/released.yaml", "api/openapi.yaml")
	var found []struct{ Operation, Path, Text string }
	if err != nil || json.Unmarshal([]byte(out), &found) != nil {
		log.Fatalf("oasdiff: %v\n%s", err, out)
	}
	text := ""
	for _, f := range found {
		text += fmt.Sprintf("%s %s: %s\n", f.Operation, f.Path, f.Text)
	}
	return text
}

func errors(all ...error) error {
	for _, err := range all {
		if err != nil {
			return err
		}
	}
	return nil
}

// oldCaller has its own copy of the names, as every program outside ours does.
const oldCaller = `package oldcaller_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func TestOldCaller(t *testing.T) {
	h := httpapi.New(disputes.NewService(memstore.New(), time.Now))
	open := func(cents string) *httptest.ResponseRecorder {
		body := ` + "`{\"merchant_id\":\"M-4\",\"payment_id\":\"P-88\",\"amount_cents\":` + cents + `,\"currency\":\"USD\",\"reason\":\"goods_not_received\"}`" + `
		res := httptest.NewRecorder()
		h.ServeHTTP(res, httptest.NewRequest("POST", "/disputes", strings.NewReader(body)))
		return res
	}
	var d struct {
		Amount int64 ` + "`json:\"amount_cents\"`" + `
	}
	if res := open("4250"); res.Code != 201 || json.Unmarshal(res.Body.Bytes(), &d) != nil || d.Amount != 4250 {
		t.Errorf("OLD CALLER: opening a dispute answered %d %s", res.Code, res.Body)
	}
	if res := open("0"); res.Code != 422 || !strings.Contains(res.Body.String(), ` + "`\"field\":\"amount_cents\"`" + `) {
		t.Errorf("OLD CALLER: an amount of 0 answered %d %s", res.Code, res.Body)
	}
}
`

// structTest is a test that many people would write. It borrows the program's
// own struct for the JSON, so it can't see that a name has changed.
const structTest = `package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func TestOpen(t *testing.T) {
	in := disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received"}
	body, _ := json.Marshal(in)
	res := httptest.NewRecorder()
	httpapi.New(disputes.NewService(memstore.New(), time.Now)).ServeHTTP(res, httptest.NewRequest("POST", "/disputes", bytes.NewReader(body)))
	var d disputes.Dispute
	if err := json.Unmarshal(res.Body.Bytes(), &d); err != nil || res.Code != 201 || d.AmountCents != 4250 {
		t.Errorf("answered %d %s", res.Code, res.Body)
	}
}
`

// structBody does the same for the test of the whole program.
const structBody = `package main

import (
	"encoding/json"

	"meridian/internal/disputes"
)

var newDispute = func() string {
	body, _ := json.Marshal(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received"})
	return string(body)
}()
`
