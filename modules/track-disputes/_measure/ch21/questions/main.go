// Command questions asks an archive of a million invented events about the past, and
// says how long the answers took.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"meridian/internal/archive"
	"meridian/internal/archive/questions"
	"meridian/measure/made"
)

var (
	ctx    = context.Background()
	spring = time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC)
	summer = time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)
)

func main() {
	dir := os.Getenv("ARCHIVE")
	folder, err := archive.OpenFolder(dir)
	made.Check(err)
	files := folder.Files()

	fmt.Println("How many disputes did we win from March to May, by reason?")
	fmt.Println("(5 runs: the median, and the fastest and the slowest)")
	fmt.Println()
	var first string
	ask := func(what string, f func() (map[string]int, error)) {
		var said string
		heap := peak(func() {
			times, err := made.Take(5, func() error {
				won, err := f()
				said = text(won)
				return err
			})
			made.Check(err)
			fmt.Printf("%-46s %s", what, times)
		})
		fmt.Printf("   %4d MB\n", heap/1_000_000)
		if first = cmp.Or(first, said); said != first {
			fmt.Printf("ANOTHER ANSWER:\n%s", said)
		}
	}
	for _, workers := range []int{1, 8} {
		ask(fmt.Sprintf("every day there is, %d at the same time", workers), func() (map[string]int, error) {
			return everything(archive.New(files, workers))
		})
	}
	for _, workers := range []int{1, 8} {
		ask(fmt.Sprintf("only the days that matter, %d at the same time", workers), func() (map[string]int, error) {
			return questions.WonByReason(ctx, archive.New(files, workers), spring, summer)
		})
	}
	ask("only the days that matter, all at the same time", func() (map[string]int, error) {
		return questions.WonByReason(ctx, archive.New(files, 400), spring, summer)
	})

	small, err := os.MkdirTemp("", "")
	made.Check(err)
	from := spring.AddDate(0, 0, -121)
	days, n := split(files, small, from, summer)
	for _, workers := range []int{1, 8} {
		ask(fmt.Sprintf("the same days as %s small files, %d at a time", made.Number(n), workers), func() (map[string]int, error) {
			return questions.WonByReason(ctx, archive.New(days, workers), spring, summer)
		})
	}
	made.Check(os.RemoveAll(small))

	postgres, err := os.ReadFile(dir + ".postgres")
	made.Check(err)
	took, said, _ := strings.Cut(string(postgres), "\n")
	fmt.Printf("%-46s %s\n", "the same events in PostgreSQL, with an index", took)
	if said != first {
		fmt.Printf("ANOTHER ANSWER:\n%s", said)
	}
	duck(dir, first)
	fmt.Printf("\nthe answer, from all of them:\n%s\n", first)

	a := archive.New(files, 8)
	june := time.Date(2027, time.July, 1, 0, 0, 0, 0, time.UTC)
	fmt.Println("The other questions, 8 days at the same time")
	fmt.Println()
	other := func(f func() (string, error)) {
		var said string
		times, err := made.Take(5, func() (err error) { said, err = f(); return err })
		made.Check(err)
		fmt.Printf("%s\n    %s\n", said, times)
	}
	other(func() (string, error) {
		history, err := questions.History(ctx, a, "D-60000", spring.AddDate(0, -2, 0), summer.AddDate(1, 0, 0))
		var names []string
		for _, r := range history {
			names = append(names, r.Time.Format("2 Jan ")+strings.TrimPrefix(r.Subject, "event.disputes."))
		}
		return "D-60000 in all the days there are: " + strings.Join(names, ", "), err
	})
	other(func() (string, error) {
		n, err := questions.WaitingAt(ctx, a, june)
		return fmt.Sprintf("waiting for their merchant when June ended: %s", made.Number(n)), err
	})
	other(func() (string, error) {
		earlier, last, err := questions.LastDay(ctx, a, made.Year, made.Year.AddDate(1, 0, 0))
		lost := func(o questions.Outcomes) string {
			return fmt.Sprintf("%s answers, %.1f of 100 lost", made.Number(o.Won+o.Lost), 100*float64(o.Lost)/float64(o.Won+o.Lost))
		}
		return "earlier: " + lost(earlier) + "; on the last day: " + lost(last), err
	})
}

// everything answers from all the files there are, as if the folders had no names.
func everything(a *archive.Archive) (map[string]int, error) {
	reasons, wins := map[string]string{}, map[string]bool{}
	for r, err := range a.Read(ctx, time.Time{}, spring.AddDate(100, 0, 0)) {
		if err != nil {
			return nil, err
		}
		if !r.Time.Before(summer) {
			continue
		}
		var f struct {
			DisputeID string `json:"dispute_id"`
			Reason    string `json:"reason"`
			Won       bool   `json:"won"`
		}
		switch strings.TrimPrefix(r.Subject, "event.disputes.") {
		case "dispute_opened":
			if err := json.Unmarshal(r.Data, &f); err != nil {
				return nil, err
			}
			reasons[f.DisputeID] = f.Reason
		case "dispute_decided":
			if err := json.Unmarshal(r.Data, &f); err != nil {
				return nil, err
			}
			if f.Won && !r.Time.Before(spring) {
				wins[f.DisputeID] = true
			}
		case "second_round_opened":
			if err := json.Unmarshal(r.Data, &f); err != nil {
				return nil, err
			}
			delete(wins, f.DisputeID)
		}
	}
	won := map[string]int{}
	for id := range wins {
		won[reasons[id]]++
	}
	return won, nil
}

func text(won map[string]int) string {
	var s strings.Builder
	for _, reason := range slices.Sorted(maps.Keys(won)) {
		fmt.Fprintf(&s, "%s %d\n", reason, won[reason])
	}
	return s.String()
}

// peak runs f and returns the most memory that was in use at any moment of it.
func peak(f func()) uint64 {
	runtime.GC()
	done, most := make(chan struct{}), make(chan uint64)
	go func() {
		var top uint64
		for {
			select {
			case <-done:
				most <- top
				return
			case <-time.After(5 * time.Millisecond):
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				top = max(top, m.HeapAlloc)
			}
		}
	}()
	f()
	close(done)
	return <-most
}

// split writes the events of some days again, ten in a file.
func split(files fs.FS, dir string, from, to time.Time) (fs.FS, int) {
	folder, err := archive.OpenFolder(dir)
	made.Check(err)
	var records []archive.Record
	for r, err := range archive.New(files, 8).Read(ctx, from, to) {
		made.Check(err)
		records = append(records, r)
	}
	made.Check(made.Keep(made.Fast{Disk: folder}, 10, records))
	n := 0
	made.Check(filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			n++
		}
		return err
	}))
	return folder.Files(), n
}

// duck asks DuckDB, when somebody has put its program in the variable DUCKDB. It reads
// the archive's own files, and then the same events as Parquet.
func duck(dir, want string) {
	program := os.Getenv("DUCKDB")
	if program == "" {
		fmt.Println("DuckDB: not asked. Put the path of its program in DUCKDB")
		return
	}
	run := func(sql string) string {
		out, err := exec.Command(program, "-csv", "-noheader", "-separator", " ", "-c", sql).CombinedOutput()
		if err != nil {
			made.Check(fmt.Errorf("DuckDB: %w: %s", err, out))
		}
		return string(out)
	}
	parquet := dir + ".parquet"
	defer os.Remove(parquet)
	version := strings.Fields(run("SELECT version()"))[0]
	source := "read_json('" + dir + "/*/*.jsonl.gz', hive_partitioning = true, columns = {id: 'VARCHAR', subject: 'VARCHAR', time: 'TIMESTAMP', kept_at: 'TIMESTAMP', correlation_id: 'VARCHAR', data: 'STRUCT(dispute_id VARCHAR, merchant_id VARCHAR, payment_id VARCHAR, amount_cents BIGINT, currency VARCHAR, reason VARCHAR, evidence_due_at TIMESTAMP, won BOOLEAN)'})"
	ask := func(what, table, days string) {
		var said string
		times, err := made.Take(5, func() error { said = run(fmt.Sprintf(springDuck, table, days)); return nil })
		made.Check(err)
		fmt.Printf("%-46s %s\n", what, times)
		if said != want {
			fmt.Printf("ANOTHER ANSWER:\n%s", said)
		}
	}
	ask("DuckDB "+version+", every day", source, "")
	ask("DuckDB "+version+", only the days that matter", source, "WHERE day >= '2026-11-01' AND day <= '2027-05-31'")
	run("COPY (SELECT id, subject, time, kept_at, correlation_id, data.* FROM " + source + " ORDER BY time) TO '" + parquet + "' (FORMAT parquet, COMPRESSION zstd)")
	info, err := os.Stat(parquet)
	made.Check(err)
	ask(fmt.Sprintf("DuckDB on one Parquet file of %.1f MB", float64(info.Size())/1e6),
		"(SELECT *, {'dispute_id': dispute_id, 'reason': reason, 'won': won} AS data FROM '"+parquet+"')", "")
}

const springDuck = `
WITH events AS (SELECT * FROM %s %s),
last AS (
    SELECT data.dispute_id AS id, arg_max(subject, time) AS subject FROM events
    WHERE ((subject = 'event.disputes.dispute_decided' AND data.won) OR subject = 'event.disputes.second_round_opened')
      AND time >= '2027-03-01' AND time < '2027-06-01' GROUP BY data.dispute_id
)
SELECT o.data.reason, count(*) FROM last JOIN events o ON o.data.dispute_id = last.id
WHERE last.subject = 'event.disputes.dispute_decided' AND o.subject = 'event.disputes.dispute_opened' AND o.time < '2027-06-01'
GROUP BY 1 ORDER BY 1`
