package statements

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/files"
	"meridian/internal/paper"
)

// longest is how long Deliver may take. Sweep relies on it.
const longest = time.Minute

// ErrGrace means that Sweep was asked to delete files that somebody may still be busy with.
var ErrGrace = errors.New("a file has to be older than that before it can be called a leftover")

// A Filing says where the file of a document lies.
type Filing struct {
	Number  string
	File    string
	Size    int64
	FiledAt time.Time
}

// Deliver makes the file of a document, saves it, and notes where it lies. A document
// keeps its first file, however often this is called.
//
// TODO: this draft writes the row first. When the file can't be saved, the row stands
// there and promises a file. Which order leaves something that does less harm? And
// every try uses the same name. Think about what Sweep does with a file from yesterday
// while a new try saves it again.
func Deliver(ctx context.Context, pool *pgxpool.Pool, store files.Store, number string, now time.Time) (Filing, error) {
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	if f, err := FileOf(ctx, pool, number); !errors.Is(err, ErrNotFound) {
		return f, err
	}
	d, err := Find(ctx, pool, number)
	if err != nil {
		return Filing{}, fmt.Errorf("%s: %w", number, err)
	}
	content, err := render(d)
	if err != nil {
		return Filing{}, fmt.Errorf("the file of %s: %w", number, err)
	}
	name := number + ".pdf"
	_, err = pool.Exec(ctx, `
		INSERT INTO statement_files (number, file, size, filed_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (number) DO NOTHING`, number, name, len(content), now)
	if err != nil {
		return Filing{}, fmt.Errorf("note the file of %s: %w", number, err)
	}
	if err := store.Save(ctx, name, content); err != nil {
		return Filing{}, err
	}
	return FileOf(ctx, pool, number)
}

// Sweep deletes the files that no document has, and says which. A file has to be older
// than grace. A younger one may belong to a Deliver that hasn't written its row yet.
//
// TODO: this draft pays no attention to grace. And it asks for the rows first and for
// the files afterwards, so a file that arrives in between looks like a leftover.
func Sweep(ctx context.Context, pool *pgxpool.Pool, store files.Store, grace time.Duration, now time.Time) (deleted []string, err error) {
	rows, err := pool.Query(ctx, `SELECT file FROM statement_files`)
	if err != nil {
		return nil, err
	}
	needed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	list, err := store.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, f := range list {
		if slices.Contains(needed, f.Name) {
			continue
		}
		if err := store.Delete(ctx, f.Name); err != nil {
			return deleted, err
		}
		deleted = append(deleted, f.Name)
	}
	return deleted, nil
}

// Undelivered returns the documents that have no file yet, the oldest first. The tables
// are the list of what is left to do, so nothing is lost when a program is killed.
func Undelivered(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT number FROM statement_documents d
		WHERE NOT EXISTS (SELECT 1 FROM statement_files f WHERE f.number = d.number)
		ORDER BY issued_at, number`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// FileOf returns where the file of a document lies.
func FileOf(ctx context.Context, pool *pgxpool.Pool, number string) (Filing, error) {
	f := Filing{Number: number}
	err := pool.QueryRow(ctx, `SELECT file, size, filed_at FROM statement_files WHERE number = $1`, number).Scan(&f.File, &f.Size, &f.FiledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Filing{}, fmt.Errorf("the file of %s: %w", number, ErrNotFound)
	}
	f.FiledAt = f.FiledAt.UTC()
	return f, err
}

// render makes the PDF of a document.
func render(d Document) ([]byte, error) {
	var text bytes.Buffer
	if err := Print(&text, d); err != nil {
		return nil, err
	}
	return paper.PDF(text.String())
}
