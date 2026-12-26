// Command size keeps a million invented events and says how much room they take, as
// files and in PostgreSQL. It leaves the archive in the folder ARCHIVE.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/archive"
	"meridian/internal/pgtest"
	"meridian/measure/made"
)

const count = 1_000_000

func main() {
	ctx := context.Background()
	records := made.Events(count)
	subjects := map[string]int{}
	var raw int64
	for _, r := range records {
		subjects[strings.TrimPrefix(r.Subject, "event.disputes.")]++
		line, err := json.Marshal(r)
		made.Check(err)
		raw += int64(len(line)) + 1
	}
	fmt.Printf("%s events, all invented, from %s to %s\n", made.Number(count),
		records[0].Time.Format(time.DateOnly), records[count-1].Time.Format(time.DateOnly))
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range subjects {
			if !yield(name) {
				return
			}
		}
	}) {
		fmt.Printf("  %-20s %9s\n", name, made.Number(subjects[name]))
	}
	line, _ := json.Marshal(records[0])
	fmt.Printf("\nthe first line:\n%s\n\n", line)

	fmt.Printf("%-40s %9s %9s %14s\n", "", "files", "MB", "bytes an event")
	show := func(what string, files int, bytes int64) {
		fmt.Printf("%-40s %9s %9.1f %14.0f\n", what, made.Number(files), float64(bytes)/1e6, float64(bytes)/count)
	}
	show("lines of JSON, not compressed", 0, raw)

	folder, err := archive.OpenFolder(os.Getenv("ARCHIVE"))
	made.Check(err)
	disk := made.Fast{Disk: folder}
	made.Check(made.Keep(disk, 1000, records))
	files, bytes, _ := weigh(os.Getenv("ARCHIVE"))
	show("the archive, 1,000 events in a batch", files, bytes)
	made.Check(archive.Merge(ctx, disk, records[count-1].Time.AddDate(0, 0, 2)))
	files, bytes, _ = weigh(os.Getenv("ARCHIVE"))
	show("the archive after Merge, a file a day", files, bytes)

	fmt.Println("\nthe same in PostgreSQL, right after it was filled")
	table, indexes := postgres(ctx, records)
	show("the table", 0, table)
	show("its primary key", 0, indexes[0])
	show("an index on subject and time", 0, indexes[1])
	show("together", 0, table+indexes[0]+indexes[1])

	ten := records[slices.IndexFunc(records, func(r archive.Record) bool { return r.Time.Month() == time.May }):]
	ten = ten[:slices.IndexFunc(ten, func(r archive.Record) bool { return r.Time.Day() > 10 })]
	fmt.Printf("\n1 to 10 May alone, %s events, by the size of a batch\n", made.Number(len(ten)))
	fmt.Printf("%-24s %9s %14s %26s\n", "", "files", "bytes an event", "in blocks of 4,096 bytes")
	for _, size := range []int{1, 10, 100, 1000} {
		dir, err := os.MkdirTemp("", "")
		made.Check(err)
		folder, err := archive.OpenFolder(dir)
		made.Check(err)
		made.Check(made.Keep(made.Fast{Disk: folder}, size, ten))
		files, bytes, blocks := weigh(dir)
		n := int64(len(ten))
		fmt.Printf("%-24s %9s %14d %26d\n", made.Number(size)+" in a batch", made.Number(files), bytes/n, blocks/n)
		if size == 1000 {
			made.Check(archive.Merge(ctx, made.Fast{Disk: folder}, ten[len(ten)-1].Time.AddDate(0, 0, 2)))
			files, bytes, blocks = weigh(dir)
			fmt.Printf("%-24s %9s %14d %26d\n", "after Merge", made.Number(files), bytes/n, blocks/n)
		}
		folder.Close()
		made.Check(os.RemoveAll(dir))
	}
}

// weigh counts the files in dir and their bytes, and what they take in blocks.
func weigh(dir string) (files int, bytes, blocks int64) {
	made.Check(filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		files++
		bytes += info.Size()
		blocks += (info.Size() + 4095) / 4096 * 4096
		return nil
	}))
	return files, bytes, blocks
}

// Table is what somebody would build who keeps all events in PostgreSQL.
const Table = `
CREATE TABLE events (
    id             uuid        PRIMARY KEY,
    subject        text        NOT NULL,
    time           timestamptz NOT NULL,
    kept_at        timestamptz NOT NULL,
    correlation_id uuid        NOT NULL,
    data           jsonb       NOT NULL
);
CREATE INDEX events_subject_time ON events (subject, time);`

func postgres(ctx context.Context, records []archive.Record) (table int64, indexes [2]int64) {
	address, drop, err := pgtest.Open(ctx)
	made.Check(err)
	defer drop()
	pool, err := pgxpool.New(ctx, address)
	made.Check(err)
	defer pool.Close()
	_, err = pool.Exec(ctx, Table)
	made.Check(err)
	_, err = pool.CopyFrom(ctx, pgx.Identifier{"events"}, []string{"id", "subject", "time", "kept_at", "correlation_id", "data"},
		pgx.CopyFromSlice(len(records), func(i int) ([]any, error) {
			r := records[i]
			return []any{r.ID, r.Subject, r.Time, r.KeptAt, r.CorrelationID, r.Data}, nil
		}))
	made.Check(err)
	_, err = pool.Exec(ctx, "VACUUM ANALYZE events")
	made.Check(err)
	made.Check(pool.QueryRow(ctx, `SELECT pg_table_size('events'), pg_relation_size('events_pkey'), pg_relation_size('events_subject_time')`).
		Scan(&table, &indexes[0], &indexes[1]))
	question(ctx, pool)
	return table, indexes
}
