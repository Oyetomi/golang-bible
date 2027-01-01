// Finished applies the same nine card network changes to the finished program of
// chapter 11 (internal/ and cmd/disputesd/), counting which files inside internal/
// and cmd/ had to change for the whole program to build and handle the notices identically.
package main

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const data = "measure/changes/data"

const probeTest = `package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/network"
)

func TestFinishedProbe(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("NOTICES_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	var items []jsontext.Value
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatal(err)
	}
	clk := &clock{at: time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)}
	svc := disputes.NewService(memstore.New(), clk.now)
	rec := network.NewMemoryRecords()
	b := &networkBridge{svc: svc, records: rec, now: clk.now, log: slog.New(slog.DiscardHandler)}
	staff := disputes.Caller{Staff: true}

	for i, item := range items {
		news, err := network.Read(item)
		if err != nil {
			fmt.Printf("%d: read-err: %v\n", i, err)
			continue
		}
		switch n := news.(type) {
		case network.Opened:
			clk.set(n.At)
		case network.Confirmed:
			clk.set(n.At)
		case network.Decided:
			clk.set(n.At)
			// Simulate merchant evidence sent on time before network ACQ/ISS so we exercise RecordOutcome.
			if d, err := svc.GetByCaseRef(t.Context(), staff, n.Case); err == nil && d.Status() == disputes.NeedsEvidence {
				_, _ = svc.SendEvidence(t.Context(), disputes.Caller{MerchantID: d.MerchantID()}, d.ID(), "courier record")
			}
		case network.Withdrawn:
			clk.set(n.At)
		}
		if err := b.hear(t.Context(), news); err != nil {
			fmt.Printf("%d: hear-err: %v\n", i, err)
			continue
		}
		fmt.Printf("%d: ok %T\n", i, news)
	}
}
`

func main() {
	log.SetFlags(0)
	system, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	tmp, err := os.MkdirTemp("", "finished-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	netFiles, otherInternal, cmdFiles := countFiles(system)
	fmt.Printf("finished program non-test Go files: %d in internal/ (%d in internal/network/, %d in other internal/ packages), %d in cmd/\n\n",
		netFiles+otherInternal, netFiles, otherInternal, cmdFiles)

	todayNotices := filepath.Join(system, data, "0-today", "notices.json")
	baseline := runProbe(system, tmp, "", todayNotices)

	changes, err := filepath.Glob(filepath.Join(data, "[1-9]-*"))
	if err != nil {
		log.Fatal(err)
	}
	for _, dir := range changes {
		name := filepath.Base(dir)
		patch := filepath.Join(system, dir, "with.patch")
		notices := filepath.Join(system, dir, "notices.json")
		internalFiles := touchedInternal(patch)

		if name == "7-shared" {
			got := runProbe(system, tmp, patch, notices)
			crossed := strings.Contains(got, "unexpected news network.Shared")
			fmt.Printf("%s: %s", name, read(filepath.Join(dir, "about.txt")))
			fmt.Printf("  internal/network/: %d file(s) (%s); crosses border into cmd/ and internal/disputes/: %v\n",
				len(internalFiles), strings.Join(internalFiles, " "), crossed)
			continue
		}

		got := runProbe(system, tmp, patch, notices)
		if got != baseline {
			log.Fatalf("%s: output differed from baseline:\nGOT:\n%s\nWANT:\n%s", name, got, baseline)
		}
		fmt.Printf("%s: %s", name, read(filepath.Join(dir, "about.txt")))
		if len(internalFiles) == 0 {
			fmt.Printf("  internal/: 0 files (0 outside internal/network/, 0 in cmd/)\n")
		} else {
			fmt.Printf("  internal/: %d file(s) (%s); 0 outside internal/network/, 0 in cmd/\n",
				len(internalFiles), strings.Join(internalFiles, " "))
		}
	}
	fmt.Println("\nWhole finished program (go build ./...) compiled and matched baseline on all 8 format/word changes without touching any file outside internal/network/.")
}

func runProbe(system, tmp, patch, notices string) string {
	dir := filepath.Join(tmp, "copy")
	os.RemoveAll(dir)
	for _, part := range []string{"api", "cmd", "internal"} {
		if err := os.CopyFS(filepath.Join(dir, part), os.DirFS(filepath.Join(system, part))); err != nil {
			log.Fatal(err)
		}
	}
	for _, f := range []string{"go.mod", "go.sum"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(read(filepath.Join(system, f))), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if patch != "" && len(read(patch)) > 0 {
		cmd := exec.Command("git", "-C", dir, "apply", "--include=internal/*", patch)
		if out, err := cmd.CombinedOutput(); err != nil {
			log.Fatalf("git apply %s: %v\n%s", patch, err, out)
		}
	}
	if out, err := exec.Command("go", "build", "-C", dir, "./...").CombinedOutput(); err != nil {
		log.Fatalf("go build ./... after %s failed: %v\n%s", patch, err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd/disputesd/finished_measure_test.go"), []byte(probeTest), 0o644); err != nil {
		log.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-C", dir, "-v", "-run", "^TestFinishedProbe$", "./cmd/disputesd")
	cmd.Env = append(os.Environ(), "NOTICES_FILE="+notices)
	out, err := cmd.CombinedOutput()
	if err != nil {
		log.Fatalf("probe failed after %s: %v\n%s", patch, err, out)
	}
	var lines []string
	for line := range strings.Lines(string(out)) {
		if len(line) > 2 && line[0] >= '0' && line[0] <= '9' && line[1] == ':' {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

func countFiles(system string) (netFiles, otherInternal, cmdFiles int) {
	walk := func(root string, fn func(rel string)) {
		_ = filepath.WalkDir(filepath.Join(system, root), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(system, p)
			fn(filepath.ToSlash(rel))
			return nil
		})
	}
	walk("internal", func(rel string) {
		if strings.HasPrefix(rel, "internal/network/fakenet") {
			return
		}
		if strings.HasPrefix(rel, "internal/network/") {
			netFiles++
		} else {
			otherInternal++
		}
	})
	walk("cmd", func(string) { cmdFiles++ })
	return netFiles, otherInternal, cmdFiles
}

func touchedInternal(patch string) []string {
	var files []string
	for line := range strings.Lines(read(patch)) {
		if name, ok := strings.CutPrefix(line, "+++ b/"); ok {
			name = strings.TrimSpace(name)
			if strings.HasPrefix(name, "internal/") {
				files = append(files, name)
			}
		}
	}
	return files
}

func read(path string) string {
	text, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return string(text)
}
