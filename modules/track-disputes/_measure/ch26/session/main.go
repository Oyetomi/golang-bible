// Session shows the finished program at work:  go run ./measure/session <scene>
//
//	live      a statement that is worked out again whenever somebody opens it
//	cents     the same three fees, with the tax worked out in two ways
//	month     issue March, run it again, and look at one statement
//	correct   Acme moves, and then March is put right
//	version   the version of PostgreSQL
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"meridian/internal/fees"
	"meridian/internal/money"
	"meridian/internal/statements"
	"meridian/measure/pgserver"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

var parties = map[string]statements.Party{
	"M-1": {LegalName: "Kestrel Tickets LP", Address: []string{"400 Broadway", "New York, NY 10013"}},
	"M-4": {LegalName: "Acme Coffee Roasters LLC", Address: []string{"12 Mill Lane", "Portland, OR 97201"}},
}

type shell struct {
	program, dir, database string
	today                  string
}

func main() {
	switch os.Args[1] {
	case "live":
		live()
		return
	case "cents":
		cents()
		return
	}
	server, err := pgserver.New()
	check(err)
	defer server.Close()
	database, err := server.Database("ch26_session")
	check(err)
	if os.Args[1] == "version" {
		conn, err := server.Connect("ch26_session")
		check(err)
		var number string
		check(conn.QueryRow(context.Background(), `SELECT split_part(current_setting('server_version'), ' ', 1)`).Scan(&number))
		fmt.Println(number)
		return
	}
	dir, err := os.MkdirTemp("", "ch26-")
	check(err)
	defer os.RemoveAll(dir)
	s := shell{filepath.Join(dir, "statements"), dir, database, "2027-04-01"}
	out, err := exec.Command("go", "build", "-o", s.program, "./cmd/statements").CombinedOutput()
	if err != nil {
		log.Fatalf("%s", out)
	}
	s.merchants()
	s.nights("nights", true)
	switch os.Args[1] {
	case "month":
		s.today = "2027-03-31"
		fmt.Println("On 31 March:")
		s.run("issue", "2027-03", "nights")
		s.today = "2027-04-01"
		fmt.Println("\nOn 1 April:")
		s.run("issue", "2027-03", "nights")
		fmt.Println("\nIt runs a second time:")
		s.run("issue", "2027-03", "nights")
		s.nights("later", false)
		fmt.Println("\nSomebody has taken D-18 out of the files:")
		s.run("issue", "2027-03", "later")
		fmt.Println()
		s.run("show", "MS-2027-000002")
	case "correct":
		s.quiet("issue", "2027-03", "nights")
		parties["M-4"] = statements.Party{LegalName: "Acme Coffee Holding Inc.", Address: []string{"99 New Road", "Seattle, WA 98101"}}
		s.merchants()
		s.nights("later", false)
		s.today = "2027-04-15"
		s.run("correct", "MS-2027-000002", "D-18 was opened by mistake", "later")
		fmt.Println("\nThe same command again:")
		s.run("correct", "MS-2027-000002", "D-18 was opened by mistake", "later")
		fmt.Println("\nAnd the statement itself:")
		s.run("show", "MS-2027-000002")
	}
}

// live is what the merchant's page did before this chapter: ask for today's name, today's
// fees and today's tax rate, and add them up.
func live() {
	open := func(day string, rate statements.Rate, to string, disputes ...string) {
		amounts := map[string]int64{"D-17": 4200, "D-18": 124_000, "D-24": 98_700}
		var lines []statements.Line
		for _, id := range disputes {
			fee := fees.Fee(fees.Dispute{ID: id, MerchantID: "M-4", AmountCents: amounts[id], Reason: "goods_not_received", OpenedAt: time.Date(2027, 3, 2, 10, 0, 0, 0, time.UTC), Round: 1}, 1)
			net, err := money.New(fee, "USD")
			check(err)
			lines = append(lines, statements.Line{Text: id, Net: net, Rate: rate})
		}
		sums, err := statements.Add(lines)
		check(err)
		fmt.Printf("March, opened on %s\n  for    %s\n  fees   %s for %s\n  tax    %s at %s\n  total  %s\n\n", day, to, sums.Net, strings.Join(disputes, ", "), sums.Tax, rate, sums.Total)
	}
	open("2 April", 1900, "Acme Coffee Roasters LLC, Portland", "D-17", "D-18", "D-24")
	open("20 June", 2000, "Acme Coffee Holding Inc., Seattle", "D-17", "D-24")
}

// cents shows both ways to round, line by line.
func cents() {
	var lines []statements.Line
	var each int64
	fmt.Printf("%-14s %10s %12s %10s\n", "", "fee", "exact tax", "rounded")
	for _, id := range []string{"D-18", "D-31", "D-52"} {
		net, err := money.New(1930, "USD")
		check(err)
		line := statements.Line{Text: id, Net: net, Rate: 1900}
		alone, err := statements.Add([]statements.Line{line})
		check(err)
		fmt.Printf("%-14s %10s %12s %10s\n", id, "19.30", "3.6670", alone.Tax)
		each += alone.Tax.Minor()
		lines = append(lines, line)
	}
	together, err := statements.Add(lines)
	check(err)
	fmt.Printf("\nround each line, then add:   %d.%02d USD\n", each/100, each%100)
	fmt.Printf("add first, then round once:  %s (exact: 11.0010)\n", together.Tax)
}

// merchants writes the list of merchants as it is today.
func (s shell) merchants() {
	text, err := json.Marshal(parties)
	check(err)
	check(os.WriteFile(filepath.Join(s.dir, "merchants.json"), text, 0o644))
}

// nights writes two nights of March, as the job of chapter 14 does.
func (s shell) nights(folder string, withD18 bool) {
	day := func(d int) time.Time { return time.Date(2027, time.March, d, 10, 0, 0, 0, time.UTC) }
	first := []fees.Dispute{
		{ID: "D-17", MerchantID: "M-4", AmountCents: 4200, Reason: "goods_not_received", OpenedAt: day(2), Round: 1},
		{ID: "D-18", MerchantID: "M-4", AmountCents: 124_000, Reason: "goods_not_received", OpenedAt: day(2), Round: 1},
		{ID: "D-19", MerchantID: "M-1", AmountCents: 8600, Reason: "goods_not_received", OpenedAt: day(2), Round: 1},
	}
	if !withD18 {
		first = append(first[:1], first[2])
	}
	second := []fees.Dispute{
		{ID: "D-24", MerchantID: "M-4", AmountCents: 98_700, Reason: "goods_not_received", OpenedAt: day(9), Round: 1},
	}
	check(os.MkdirAll(filepath.Join(s.dir, folder), 0o755))
	for d, disputes := range map[int][]fees.Dispute{3: first, 10: second} {
		file, err := os.Create(filepath.Join(s.dir, folder, fmt.Sprintf("2027-03-%02d.txt", d)))
		check(err)
		check(fees.RunNight(fees.Night{Run: time.Date(2027, time.March, d, 0, 30, 0, 0, time.UTC), Disputes: disputes}, file))
		check(file.Close())
	}
}

func (s shell) run(args ...string) {
	shown := make([]string, len(args))
	for i, a := range args {
		if shown[i] = a; strings.Contains(a, " ") {
			shown[i] = `"` + a + `"`
		}
	}
	fmt.Println("$ statements " + strings.Join(shown, " "))
	fmt.Print(s.quiet(args...))
}

func (s shell) quiet(args ...string) string {
	cmd := exec.Command(s.program, args...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "DATABASE_URL="+s.database, "MERCHANTS=merchants.json", "TODAY="+s.today)
	out, _ := cmd.CombinedOutput() // a refusal is part of what the session shows
	return string(out)
}
