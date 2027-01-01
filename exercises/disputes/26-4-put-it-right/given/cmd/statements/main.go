// Command statements issues the monthly statements from the files that the nightly fee
// job of chapter 14 writes.
//
//	statements issue 2027-03 nights/             all merchants of that month
//	statements show MS-2027-000001
//	statements correct MS-2027-000001 "why" nights/
//
// DATABASE_URL names the database. MERCHANTS names a JSON file with the legal name and
// the address that each merchant has today. TODAY=2027-04-01 pretends that it's that
// day, so that you can try things out.
package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/money"
	"meridian/internal/statements"
)

// homeRate is the tax that Meridian adds to its fees. The rate is invented. Which one is
// right depends on the country, the service and the customer: chapter 27 asks for it.
const homeRate statements.Rate = 1900

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "statements:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := statements.Migrate(ctx, pool); err != nil {
		return err
	}
	now, err := today()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 3 && args[0] == "issue":
		return issue(ctx, pool, statements.Month(args[1]), args[2], now, out)
	case len(args) == 2 && args[0] == "show":
		d, err := statements.Find(ctx, pool, args[1])
		if err != nil {
			return fmt.Errorf("%s: %w", args[1], err)
		}
		return statements.Print(out, d)
	case len(args) == 4 && args[0] == "correct":
		was, err := statements.Find(ctx, pool, args[1])
		if err != nil {
			return fmt.Errorf("%s: %w", args[1], err)
		}
		lines, err := fees(args[3], was.Month)
		if err != nil {
			return err
		}
		right := lines[was.Merchant]
		if len(right) == 0 {
			// Everything was wrong. The correction still has to say something.
			none, err := money.New(0, was.Due.Currency())
			if err != nil {
				return err
			}
			right = []statements.Line{{Text: "No fees", Net: none, Rate: homeRate}}
		}
		d, err := statements.Correct(ctx, pool, directory{}, args[1], args[2], right, now)
		if err != nil {
			return err
		}
		return statements.Print(out, d)
	}
	return errors.New("issue <month> <folder> | show <number> | correct <number> <reason> <folder>")
}

func today() (time.Time, error) {
	if day := os.Getenv("TODAY"); day != "" {
		return time.Parse(time.DateOnly, day)
	}
	return time.Now(), nil
}

// issue issues the statements of a month. One merchant's trouble doesn't stop the others,
// and running it again issues only what is missing.
func issue(ctx context.Context, pool *pgxpool.Pool, month statements.Month, folder string, now time.Time, out io.Writer) error {
	if month >= statements.MonthOf(now) {
		return fmt.Errorf("%s isn't over yet, so more fees can come", month)
	}
	lines, err := fees(folder, month)
	if err != nil {
		return err
	}
	var failed []error
	for _, merchant := range slices.Sorted(maps.Keys(lines)) {
		draft := statements.Draft{Merchant: merchant, Month: month, Lines: lines[merchant]}
		d, err := statements.Issue(ctx, pool, directory{}, draft, now)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		fmt.Fprintf(out, "%s  %-5s %s\n", d.Number, d.Merchant, d.Sums.Total)
	}
	return errors.Join(failed...)
}

// fees reads the nights of a month and returns the lines for each merchant.
func fees(folder string, month statements.Month) (map[string][]statements.Line, error) {
	names, err := filepath.Glob(filepath.Join(folder, string(month)+"-*.txt"))
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no files for %s in %s", month, folder)
	}
	lines := map[string][]statements.Line{}
	for _, name := range names { // Glob sorts them, so the oldest night comes first
		if err := night(name, lines); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return lines, nil
}

func night(name string, lines map[string][]statements.Line) error {
	file, err := os.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	var sum, want int64 = 0, -1
	for in := bufio.NewScanner(file); ; {
		if !in.Scan() {
			// A job that died has written no last line, or a sum that doesn't fit.
			if want != sum {
				return cmp.Or(in.Err(), fmt.Errorf("the fees add up to %d, and the last line says %d", sum, want))
			}
			return in.Err()
		}
		part := strings.Split(in.Text(), ";")
		switch {
		case part[0] == "H":
		case part[0] == "T" && len(part) == 2:
			if want, err = strconv.ParseInt(part[1], 10, 64); err != nil {
				return err
			}
		case len(part) == 3:
			cents, err := strconv.ParseInt(part[2], 10, 64)
			if err != nil {
				return err
			}
			net, err := money.New(cents, "USD")
			if err != nil {
				return err
			}
			sum += cents
			lines[part[1]] = append(lines[part[1]], statements.Line{Text: "Dispute " + part[0], Net: net, Rate: homeRate})
		default:
			return fmt.Errorf("a line that we don't know: %q", in.Text())
		}
	}
}

// directory looks merchants up in the file that MERCHANTS names.
type directory struct{}

func (directory) Party(_ context.Context, merchant string) (statements.Party, error) {
	text, err := os.ReadFile(os.Getenv("MERCHANTS"))
	if err != nil {
		return statements.Party{}, err
	}
	var all map[string]statements.Party
	if err := json.Unmarshal(text, &all); err != nil {
		return statements.Party{}, err
	}
	p, known := all[merchant]
	if !known {
		return p, fmt.Errorf("no legal name for %s", merchant)
	}
	return p, nil
}
