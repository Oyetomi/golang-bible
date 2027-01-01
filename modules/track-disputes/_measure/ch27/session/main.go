// Session shows the finished program at work:  go run ./measure/session <scene>
//
//	quote     a price that Acme says yes to, twice, and one that ends
//	month     the tax service goes away in the middle of March, and comes back
//	version   the version of PostgreSQL
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/fees"
	"meridian/internal/money"
	"meridian/internal/quotes"
	"meridian/internal/tax/faketax"
	"meridian/measure/pgserver"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	server, err := pgserver.New()
	check(err)
	defer server.Close()
	database, err := server.Database("ch27_session")
	check(err)
	switch os.Args[1] {
	case "version":
		conn, err := server.Connect("ch27_session")
		check(err)
		var number string
		check(conn.QueryRow(context.Background(), `SELECT split_part(current_setting('server_version'), ' ', 1)`).Scan(&number))
		fmt.Println(number)
	case "quote":
		quote(database)
	case "month":
		month(database)
	}
}

func quote(database string) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	check(quotes.Migrate(ctx, pool))
	monday := time.Date(2027, time.April, 5, 9, 0, 0, 0, time.UTC)
	saturday := time.Date(2027, time.April, 10, 0, 0, 0, 0, time.UTC)
	price, err := money.New(1500, "USD")
	check(err)
	offer := func(dispute string) quotes.Quote {
		q, err := quotes.Offer(ctx, pool, quotes.Quote{Dispute: dispute, Merchant: "M-4", What: "a second round", Price: price, Until: saturday, OfferedAt: monday})
		check(err)
		fmt.Printf("%s  quote %d: %s for %s, %s\n", monday.Format("Mon 15:04"), q.ID, q.What, q.Dispute, q.Price)
		return q
	}
	yes := func(q quotes.Quote, at time.Time) {
		got, err := quotes.Accept(ctx, pool, q.ID, "M-4", at)
		if err != nil {
			fmt.Printf("%s  yes to quote %d: %v\n", at.Format("Mon 15:04"), q.ID, err)
			return
		}
		fmt.Printf("%s  yes to quote %d: %s, accepted %s\n", at.Format("Mon 15:04"), q.ID, got.Price, got.AcceptedAt.Format("Mon 15:04"))
	}
	first, second := offer("D-17"), offer("D-24")
	fmt.Println("Wed        the price list says 18.00 USD from now on")
	yes(first, saturday.Add(-time.Minute))
	yes(first, saturday.Add(time.Minute))
	yes(second, saturday.Add(time.Minute))
}

type shell struct{ program, dir, database, tax string }

func month(database string) {
	dir, err := os.MkdirTemp("", "ch27-")
	check(err)
	defer os.RemoveAll(dir)
	service := faketax.New(map[string]string{"NY": "8.5", "OR": "19"})
	server := httptest.NewServer(service)
	defer server.Close()
	s := shell{filepath.Join(dir, "statements"), dir, database, server.URL}
	out, err := exec.Command("go", "build", "-o", s.program, "./cmd/statements").CombinedOutput()
	if err != nil {
		log.Fatalf("%s", out)
	}
	type merchant struct {
		LegalName string
		Address   []string
		Place     string
	}
	text, err := json.Marshal(map[string]merchant{
		"M-1": {"Kestrel Tickets LP", []string{"400 Broadway", "New York, NY 10013"}, "NY"},
		"M-4": {"Acme Coffee Roasters LLC", []string{"12 Mill Lane", "Portland, OR 97201"}, "OR"},
		"M-7": {"Lantern Books LLC", []string{"9 Hudson Street", "New York, NY 10013"}, "NY"},
		"M-9": {"Harbour Hotels Inc.", []string{"1 Pier Road", "Astoria, OR 97103"}, "OR"},
	})
	check(err)
	check(os.WriteFile(filepath.Join(dir, "merchants.json"), text, 0o644))
	s.nights()

	service.Break(func(w http.ResponseWriter, _ *http.Request) bool {
		if service.Asked() == 1 {
			return false
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	})
	fmt.Println("The tax service answers one question, and then it's gone:")
	s.run("issue", "2027-03", "nights")
	service.Break(nil)
	fmt.Println("\nOne hour later, it's back:")
	s.run("issue", "2027-03", "nights")
	files, err := os.ReadDir(filepath.Join(dir, "files"))
	check(err)
	fmt.Println("\n$ ls files")
	for _, f := range files {
		fmt.Println(f.Name())
	}
	// What a killed program would have left behind the day before.
	left := filepath.Join(dir, "files", "MS-2027-000001-LEFTBEHINDBYAKILLEDPROGRAM.pdf")
	check(os.WriteFile(left, []byte("%PDF-1.4"), 0o600))
	check(os.Chtimes(left, time.Time{}, time.Now().Add(-25*time.Hour)))
	fmt.Println("\nThe next night, with a file from a killed program in the folder:")
	s.run("sweep")
}

// nights writes one night of March, as the job of chapter 14 does.
func (s shell) nights() {
	opened := time.Date(2027, time.March, 2, 10, 0, 0, 0, time.UTC)
	var disputes []fees.Dispute
	for _, d := range []struct {
		id, merchant string
		cents        int64
	}{{"D-17", "M-4", 4200}, {"D-18", "M-4", 124_000}, {"D-19", "M-1", 8600}, {"D-20", "M-7", 5100}, {"D-21", "M-9", 9900}} {
		disputes = append(disputes, fees.Dispute{ID: d.id, MerchantID: d.merchant, AmountCents: d.cents, Reason: "goods_not_received", OpenedAt: opened, Round: 1})
	}
	check(os.MkdirAll(filepath.Join(s.dir, "nights"), 0o755))
	file, err := os.Create(filepath.Join(s.dir, "nights", "2027-03-03.txt"))
	check(err)
	check(fees.RunNight(fees.Night{Run: time.Date(2027, time.March, 3, 0, 30, 0, 0, time.UTC), Disputes: disputes}, file))
	check(file.Close())
}

func (s shell) run(args ...string) {
	fmt.Println("$ statements " + strings.Join(args, " "))
	cmd := exec.Command(s.program, args...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "DATABASE_URL="+s.database, "MERCHANTS=merchants.json", "TODAY=2027-04-01", "FILES=files", "TAX_URL="+s.tax)
	start := time.Now()
	out, _ := cmd.CombinedOutput() // a refusal is part of what the session shows
	fmt.Print(string(out))
	if took := time.Since(start); took > 5*time.Second {
		fmt.Printf("(this took %d seconds)\n", int(took.Seconds()))
	}
}
