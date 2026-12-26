// Questions asks both designs the same things, and prints the SQL and the answers.
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/measure/made"
)

//go:embed questions.sql
var questions string

func main() {
	n := flag.Int("disputes", 100_000, "how many disputes")
	flag.Parse()
	if err := ask(context.Background(), *n); err != nil {
		log.Fatal(err)
	}
}

func ask(ctx context.Context, n int) error {
	pool, remove, err := made.Database(ctx)
	if err != nil {
		return err
	}
	defer remove()
	events, err := made.Fill(ctx, pool, n)
	if err != nil {
		return err
	}
	fmt.Printf("%d disputes, %d events, all invented\n", n, events)
	for part := range strings.SplitSeq(questions, "\n-- ? ") {
		title, sql, found := strings.Cut(part, "\n")
		if !found || strings.HasPrefix(part, "--") {
			continue // what comes before the first question
		}
		fmt.Printf("\n== %s\n", title)
		if err := answer(ctx, pool, sql); err != nil {
			return fmt.Errorf("%s: %w", title, err)
		}
	}
	return nil
}

func answer(ctx context.Context, pool *pgxpool.Pool, sql string) error {
	fmt.Println(strings.TrimSpace(sql))
	fmt.Println()
	took, err := made.Take(5, func() error {
		_, err := pool.Exec(ctx, sql)
		return err
	})
	if err != nil {
		return err
	}
	rows, err := pool.Query(ctx, sql)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	var heads []string
	for _, f := range rows.FieldDescriptions() {
		heads = append(heads, f.Name)
	}
	fmt.Fprintln(out, strings.Join(heads, "\t"))
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return err
		}
		var cells []string
		for _, v := range values {
			switch x := v.(type) {
			case time.Time:
				v = x.UTC().Format("2 Jan 2006 15:04")
			case pgtype.Numeric:
				v, _ = x.Value()
			}
			cells = append(cells, fmt.Sprint(v))
		}
		fmt.Fprintln(out, strings.Join(cells, "\t"))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	out.Flush()
	fmt.Printf("(5 runs: the median, then the fastest and the slowest: %s)\n", strings.Join(strings.Fields(took.String()), " "))
	return nil
}
