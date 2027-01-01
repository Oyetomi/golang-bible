// Command kills lets a program deliver statements, kills it at a random moment, and
// starts it again, 200 times. Then it counts what is left behind.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/files"
	"meridian/internal/money"
	"meridian/internal/paper"
	"meridian/internal/statements"
	"meridian/measure/pgserver"
)

const (
	kills = 200
	lines = 300 // on each statement
)

const (
	rowFirst      = "row first, file written in place"
	rowFirstWhole = "row first, file whole or not at all"
	sameName      = "file first, always the same name"
	ownName       = "file first, a new name for each try"
)

var april = time.Date(2027, time.April, 1, 0, 0, 0, 0, time.UTC)

func main() {
	if len(os.Args) > 1 {
		log.Fatal(work(context.Background(), os.Args[1], os.Args[2], os.Args[3]))
	}
	s, err := pgserver.New()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	fmt.Printf("each way: a program delivers statements with %d lines, and is killed %d times\n\n", lines, kills)
	fmt.Printf("%-38s %10s %14s %12s %11s %10s\n", "", "delivered", "no file there", "half a file", "unfinished", "orphans")
	for i, way := range []string{rowFirst, rowFirstWhole, sameName, ownName} {
		if err := measure(context.Background(), s, i, way); err != nil {
			log.Print(err)
			return
		}
	}
}

func measure(ctx context.Context, s *pgserver.Server, i int, way string) error {
	address, err := s.Database(fmt.Sprintf("ch27_kills_%d", i))
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := statements.Migrate(ctx, pool); err != nil {
		return err
	}
	if err := issue(ctx, pool, 3_000); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "kills-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for range kills {
		cmd := exec.Command(os.Args[0], way, address, dir)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			return err
		}
		// It says when it begins, so that we don't kill it before it does anything.
		if _, err := out.Read(make([]byte, 1)); err != nil {
			return fmt.Errorf("the program ended by itself: %w", err)
		}
		time.Sleep(rand.N(20 * time.Millisecond))
		if err := cmd.Process.Kill(); err != nil {
			return err
		}
		_ = cmd.Wait()
	}
	return count(ctx, pool, dir, way)
}

func count(ctx context.Context, pool *pgxpool.Pool, dir, way string) error {
	rows, err := pool.Query(ctx, `SELECT file, size FROM statement_files`)
	if err != nil {
		return err
	}
	defer rows.Close()
	known := map[string]bool{}
	missing, half := 0, 0
	for rows.Next() {
		var name string
		var size int64
		if err := rows.Scan(&name, &size); err != nil {
			return err
		}
		known[name] = true
		info, err := os.Stat(filepath.Join(dir, name))
		switch {
		case errors.Is(err, os.ErrNotExist):
			missing++
		case err != nil:
			return err
		case info.Size() != size:
			half++
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	all, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	left, unfinished := 0, 0
	for _, e := range all {
		switch {
		case strings.HasPrefix(e.Name(), "."):
			unfinished++ // NewDir clears it away after an hour
		case !known[e.Name()]:
			left++
		}
	}
	fmt.Printf("%-38s %10d %14d %12d %11d %10d\n", way, len(known), missing, half, unfinished, left)
	return nil
}

type anybody struct{}

func (anybody) Party(context.Context, string) (statements.Party, error) {
	return statements.Party{LegalName: "Acme Coffee Roasters LLC", Address: []string{"12 Mill Road"}}, nil
}

// issue makes statements that have no file yet.
func issue(ctx context.Context, pool *pgxpool.Pool, n int) error {
	fee, err := money.New(1500, "USD")
	if err != nil {
		return err
	}
	fees := make([]statements.Line, lines)
	for i := range fees {
		fees[i] = statements.Line{Text: fmt.Sprintf("Dispute D-%d", i+1), Net: fee, Rate: 1900}
	}
	for i := range n {
		if _, err := statements.Issue(ctx, pool, anybody{}, statements.Draft{Merchant: fmt.Sprintf("M-%d", i+1), Month: "2027-03", Lines: fees}, april); err != nil {
			return err
		}
	}
	return nil
}

// work delivers statements until it's killed.
func work(ctx context.Context, way, address, dir string) error {
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	store, err := files.NewDir(dir)
	if err != nil {
		return err
	}
	numbers, err := statements.Undelivered(ctx, pool)
	if err != nil {
		return err
	}
	fmt.Print("b")
	for _, number := range numbers {
		if way == ownName {
			if _, err := statements.Deliver(ctx, pool, store, number, april); err != nil {
				return err
			}
			continue
		}
		d, err := statements.Find(ctx, pool, number)
		if err != nil {
			return err
		}
		var text bytes.Buffer
		if err := statements.Print(&text, d); err != nil {
			return err
		}
		content, err := paper.PDF(text.String())
		if err != nil {
			return err
		}
		name := number + ".pdf"
		row := func() error {
			_, err := pool.Exec(ctx, `INSERT INTO statement_files (number, file, size, filed_at) VALUES ($1, $2, $3, $4)`, number, name, len(content), april)
			return err
		}
		file := func() error { return store.Save(ctx, name, content) }
		if way == rowFirst {
			file = func() error { return os.WriteFile(filepath.Join(dir, name), content, 0o600) }
		}
		first, second := row, file
		if way == sameName {
			first, second = file, row
		}
		if err := errors.Join(first(), second()); err != nil {
			return err
		}
	}
	return errors.New("there is nothing left to deliver")
}
