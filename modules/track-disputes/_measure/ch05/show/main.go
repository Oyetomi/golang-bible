// Show prints the transcripts that chapter 5 quotes. Its argument says which one.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/api"
	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
)

func main() {
	shows := map[string]func(context.Context) error{"answers": answers, "words": words, "chain": chain, "thrice": thrice}
	if len(os.Args) != 2 || shows[os.Args[1]] == nil {
		log.Fatal("name one of answers, words, chain, thrice")
	}
	if err := shows[os.Args[1]](context.Background()); err != nil {
		log.Fatal(err)
	}
}

const newDispute = `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`

// answers shows what callers read, and what our log says, for four failures of the
// real service with a real database.
func answers(ctx context.Context) error {
	address, remove, err := pgtest.Open(ctx)
	if err != nil {
		return err
	}
	defer remove()
	pool, err := pgxpool.New(ctx, address+"&lock_timeout=300ms")
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}
	staff, staffEntry := httpapi.NewToken("staff")
	acme, acmeEntry := httpapi.NewToken("M-4")
	tokens, err := httpapi.ParseTokens(staffEntry + "," + acmeEntry)
	if err != nil {
		return err
	}
	var written bytes.Buffer
	now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	service := disputes.NewService(pgstore.New(pool), func() time.Time { return now })
	noTime := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}
	srv := httptest.NewServer(httpapi.New(service, tokens, slog.New(slog.NewTextHandler(&written, noTime))))
	defer srv.Close()

	ask := func(token, method, path, body string) error {
		written.Reset()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		text, err := io.ReadAll(res.Body)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s\n", method, path)
		if body != "" {
			fmt.Println(body)
		}
		fmt.Printf("=> %s\n%s", res.Status, text)
		fmt.Printf("our log: %s\n\n", cmpOr(strings.TrimSpace(written.String()), "(nothing)"))
		return nil
	}
	if err := ask(staff, "POST", "/disputes", newDispute); err != nil {
		return err
	}
	if err := ask(staff, "POST", "/disputes", strings.Replace(newDispute, "4250", `"42.50"`, 1)); err != nil {
		return err
	}

	fmt.Println("--- somebody else holds the row of D-1")
	other, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := other.Exec(ctx, "SELECT * FROM disputes WHERE id = 'D-1' FOR UPDATE"); err != nil {
		return err
	}
	if err := ask(acme, "POST", "/disputes/D-1/evidence", `{"text":"courier record"}`); err != nil {
		return err
	}
	if err := other.Rollback(ctx); err != nil {
		return err
	}

	fmt.Println("--- a week later")
	now = now.Add(disputes.EvidenceWindow)
	if err := ask(acme, "POST", "/disputes/D-1/evidence", `{"text":"courier record"}`); err != nil {
		return err
	}

	fmt.Println("--- somebody has renamed the table")
	if _, err := pool.Exec(ctx, "ALTER TABLE disputes RENAME TO moved"); err != nil {
		return err
	}
	return ask(acme, "GET", "/disputes/D-1", "")
}

func cmpOr(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// words shows what package json says about an amount that is a text.
func words(context.Context) error {
	dec := json.NewDecoder(strings.NewReader(strings.Replace(newDispute, "4250", `"42.50"`, 1)))
	fmt.Println(dec.Decode(new(api.NewDispute)))
	return nil
}

// chain shows what Is, As and AsType say about one error with three layers.
func chain(ctx context.Context) error {
	address, remove, err := pgtest.Open(ctx)
	if err != nil {
		return err
	}
	defer remove()
	pool, err := pgxpool.New(ctx, address+"&lock_timeout=100ms")
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}
	store := pgstore.New(pool)
	opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	if _, err := store.Add(ctx, disputes.Dispute{
		MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		Status: disputes.NeedsEvidence, OpenedAt: opened, EvidenceDueAt: opened.Add(disputes.EvidenceWindow),
	}); err != nil {
		return err
	}
	other, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer other.Rollback(ctx)
	if _, err := other.Exec(ctx, "SELECT * FROM disputes WHERE id = 'D-1' FOR UPDATE"); err != nil {
		return err
	}
	_, err = store.Update(ctx, disputes.Caller{Staff: true}, "D-1", func(*disputes.Dispute) error { return nil })
	for depth := 0; err != nil; depth++ {
		fmt.Printf("%d  %T\n   %v\n", depth, err, err)
		err = errors.Unwrap(err)
	}
	return nil
}

// thrice shows the log of a program in which every layer logs what it returns.
func thrice(context.Context) error {
	out := log.New(os.Stdout, "", 0)
	cause := errors.New("connection refused")
	store := func() error {
		err := fmt.Errorf("get dispute D-17: %w", cause)
		out.Print("store: ", err)
		return err
	}
	service := func() error {
		err := store()
		if err != nil {
			out.Print("service: ", err)
		}
		return err
	}
	if err := service(); err != nil {
		out.Print("web: ", err)
	}
	return nil
}
