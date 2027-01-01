// Command statements issues the monthly statements from the files that the nightly fee
// job of chapter 14 writes.
//
//	statements issue 2027-03 nights/             all merchants of that month
//	statements show MS-2027-000001
//	statements correct MS-2027-000001 "why" nights/
//	statements sweep                             files that no statement has
//
// DATABASE_URL names the database. MERCHANTS names a JSON file with the legal name and
// the address that each merchant has today, and the place whose tax they pay. TAX_URL
// says where the tax service is, and FILES names the folder for the PDFs. TODAY=2027-04-01 pretends that it's that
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
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/files"
	"meridian/internal/money"
	"meridian/internal/statements"
	"meridian/internal/tax"
)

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
	store, err := files.NewDir(cmp.Or(os.Getenv("FILES"), "files"))
	if err != nil {
		return err
	}
	defer store.Close()
	taxes := newRates(tax.NewClient(os.Getenv("TAX_URL"), http.DefaultClient).Rate)
	switch {
	case len(args) == 3 && args[0] == "issue":
		// The files come after all the statements, and also for those of an earlier run.
		return errors.Join(
			issue(ctx, pool, taxes, statements.Month(args[1]), args[2], now, out),
			deliver(ctx, pool, store, now, out))
	case len(args) == 1 && args[0] == "sweep":
		deleted, err := statements.Sweep(ctx, pool, store, 24*time.Hour, time.Now())
		fmt.Fprintf(out, "files deleted that no statement has: %d\n", len(deleted))
		return err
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
			right = []statements.Line{{Text: "No fees", Net: none}}
		}
		// The rate of the month that we correct, and not today's.
		if err := addRates(ctx, taxes, was.Merchant, was.Month, right); err != nil {
			return err
		}
		d, err := statements.Correct(ctx, pool, directory{}, args[1], args[2], right, now)
		if err != nil {
			return err
		}
		return statements.Print(out, d)
	}
	return errors.New("issue <month> <folder> | show <number> | correct <number> <reason> <folder> | sweep")
}

func today() (time.Time, error) {
	if day := os.Getenv("TODAY"); day != "" {
		return time.Parse(time.DateOnly, day)
	}
	return time.Now(), nil
}

// issue issues the statements of a month. One merchant's trouble doesn't stop the others,
// and running it again issues only what is missing.
func issue(ctx context.Context, pool *pgxpool.Pool, taxes *rates, month statements.Month, folder string, now time.Time, out io.Writer) error {
	if month >= statements.MonthOf(now) {
		return fmt.Errorf("%s isn't over yet, so more fees can come", month)
	}
	lines, err := fees(folder, month)
	if err != nil {
		return err
	}
	var failed []error
	for _, merchant := range slices.Sorted(maps.Keys(lines)) {
		if err := addRates(ctx, taxes, merchant, month, lines[merchant]); err != nil {
			failed = append(failed, err)
			continue
		}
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

// addRates puts the tax rate of the merchant's place into the lines. It's asked for
// before the statement gets its number, so nobody waits for the tax service while we
// hold the row that all the others need.
func addRates(ctx context.Context, taxes *rates, merchant string, month statements.Month, lines []statements.Line) error {
	m, err := lookUp(merchant)
	if err != nil {
		return err
	}
	first, err := time.Parse("2006-01", string(month))
	if err != nil {
		return err
	}
	rate, err := taxes.of(ctx, m.Place, first.AddDate(0, 1, -1))
	if err != nil {
		return fmt.Errorf("the tax for %s: %w", merchant, err)
	}
	for i := range lines {
		lines[i].Rate = rate
	}
	return nil
}

// deliver makes the files that are missing.
func deliver(ctx context.Context, pool *pgxpool.Pool, store files.Store, now time.Time, out io.Writer) error {
	numbers, err := statements.Undelivered(ctx, pool)
	if err != nil {
		return err
	}
	var failed []error
	for _, number := range numbers {
		if _, err := statements.Deliver(ctx, pool, store, number, now); err != nil {
			failed = append(failed, err)
		}
	}
	fmt.Fprintf(out, "new files: %d\n", len(numbers)-len(failed))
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
			lines[part[1]] = append(lines[part[1]], statements.Line{Text: "Dispute " + part[0], Net: net})
		default:
			return fmt.Errorf("a line that we don't know: %q", in.Text())
		}
	}
}

// A merchant is an entry in the file that MERCHANTS names.
type merchant struct {
	statements.Party
	Place string // whose tax they pay
}

func lookUp(id string) (merchant, error) {
	text, err := os.ReadFile(os.Getenv("MERCHANTS"))
	if err != nil {
		return merchant{}, err
	}
	var all map[string]merchant
	if err := json.Unmarshal(text, &all); err != nil {
		return merchant{}, err
	}
	m, known := all[id]
	if !known {
		return m, fmt.Errorf("no legal name for %s", id)
	}
	return m, nil
}

// directory tells package statements who a merchant is today.
type directory struct{}

func (directory) Party(_ context.Context, id string) (statements.Party, error) {
	m, err := lookUp(id)
	return m.Party, err
}
