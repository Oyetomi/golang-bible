// Show prints what chapter 12 shows of the books, of the compiler and of our map.
//
//	go run ./measure/show life       D-17, and what the ledger says after each change
//	go run ./measure/show compiler   what Go says about internal folders and about circles
//	go run ./measure/show map        what the test says when the network layer imports the disputes
//
// run.sh puts cmd/disputesd/books.go beside this file, so the hook is the real one.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"meridian/internal/contextmap"
	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/ledger"
	"meridian/measure/pgserver"
)

func main() {
	var err error
	switch os.Args[1] {
	case "life":
		err = life(context.Background())
	case "compiler":
		err = compiler()
	case "map":
		err = lookAtMap()
	default:
		err = errors.New("say life, compiler or map")
	}
	if err != nil {
		log.Fatal(err)
	}
}

func life(ctx context.Context) (err error) {
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	pool, err := server.Pool(ctx, 0)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := ledger.Migrate(ctx, pool); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `ALTER SEQUENCE dispute_numbers RESTART WITH 17`); err != nil {
		return err
	}
	at := func(month time.Month, day int) time.Time { return time.Date(2027, month, day, 9, 0, 0, 0, time.UTC) }
	store := pgstore.New(pool, book)
	d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}, at(time.March, 1))
	if err != nil {
		return err
	}
	if d, err = store.Add(ctx, d); err != nil {
		return err
	}
	say := func(what string) error {
		balances, err := ledger.Balances(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s\n", d.ID(), what)
		quiet := true
		for _, b := range balances {
			if b.Amount.Minor() != 0 {
				quiet = false
				fmt.Printf("  %-14s %12v\n", b.Account, b.Amount)
			}
		}
		if quiet {
			fmt.Println("  (every account is at zero)")
		}
		return nil
	}
	if err := say("is opened"); err != nil {
		return err
	}
	credit := func(number string, cents int64) func(*disputes.Dispute) error {
		return func(d *disputes.Dispute) error {
			c, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: disputes.CreditID(number), AmountMinor: cents, Currency: "USD"}, at(time.March, 3))
			return errors.Join(err, d.GiveEarlyCredit(c))
		}
	}
	send := func(at time.Time) func(*disputes.Dispute) error {
		return func(d *disputes.Dispute) error { return d.SendEvidence("courier record", at) }
	}
	for _, step := range []struct {
		what   string
		change func(*disputes.Dispute) error
	}{
		{"gets $20.00 early", credit("F-301", 2000)},
		{"has evidence", send(at(time.March, 5))},
		{"is won", func(d *disputes.Dispute) error { return d.Win(at(time.March, 24)) }},
		{"goes into round 2", func(d *disputes.Dispute) error { return d.OpenSecondRound(at(time.April, 2), at(time.April, 2)) }},
		{"has evidence again", send(at(time.April, 5))},
		{"is lost", func(d *disputes.Dispute) error { return d.Lose(at(time.April, 20)) }},
	} {
		if d, err = store.Update(ctx, disputes.Caller{Staff: true}, d.ID(), step.change); err != nil {
			return err
		}
		if err := say(step.what); err != nil {
			return err
		}
	}
	return nil
}

func compiler() error {
	for _, c := range []struct {
		title string
		files map[string]string
	}{
		{"notify imports a package below internal/ledger/internal", map[string]string{
			"internal/ledger/ledger.go":                "package ledger\n\nimport _ \"meridian/internal/ledger/internal/accounts\"\n",
			"internal/ledger/internal/accounts/all.go": "package accounts\n",
			"internal/notify/notify.go":                "package notify\n\nimport _ \"meridian/internal/ledger/internal/accounts\"\n",
		}},
		{"disputes imports ledger, and ledger imports disputes", map[string]string{
			"internal/disputes/dispute.go": "package disputes\n\nimport _ \"meridian/internal/ledger\"\n",
			"internal/ledger/ledger.go":    "package ledger\n\nimport _ \"meridian/internal/disputes\"\n",
		}},
		{"disputes/pgstore imports ledger, and ledger imports disputes", map[string]string{
			"internal/disputes/dispute.go":         "package disputes\n",
			"internal/disputes/pgstore/pgstore.go": "package pgstore\n\nimport _ \"meridian/internal/ledger\"\n",
			"internal/ledger/ledger.go":            "package ledger\n\nimport _ \"meridian/internal/disputes\"\n",
		}},
	} {
		dir, err := os.MkdirTemp("", "ch12-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		c.files["go.mod"] = "module meridian\n\ngo 1.27\n"
		for name, text := range c.files {
			name = filepath.Join(dir, name)
			if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(text), 0o644)); err != nil {
				return err
			}
		}
		cmd := exec.Command("go", "build", "./...")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		fmt.Printf("%s\n$ go build ./...\n%s", c.title, out)
		if err == nil {
			fmt.Println("(no complaint)")
		}
		fmt.Println()
	}
	return nil
}

// lookAtMap puts chapter 11's import back and asks the map about it.
func lookAtMap() error {
	name := "internal/network/errors.go"
	text, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	defer os.WriteFile(name, text, 0o644)
	old := strings.ReplaceAll(string(text), `"meridian/internal/failure"`, `"meridian/internal/disputes"`)
	if err := os.WriteFile(name, []byte(strings.ReplaceAll(old, "failure.", "disputes.")), 0o644); err != nil {
		return err
	}
	bad, err := contextmap.Forbidden(os.DirFS("."), contextmap.Uses)
	if err != nil {
		return err
	}
	fmt.Println(strings.Join(bad, "\n"))
	return nil
}
