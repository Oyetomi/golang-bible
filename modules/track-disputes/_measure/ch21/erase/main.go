// Command erase seals the invented evidence of 1,000 disputes, puts it into an archive,
// throws one key away, and then tries everything to read that evidence again.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"meridian/internal/archive"
	"meridian/measure/made"
)

const disputes = 1000

func main() {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "")
	made.Check(err)
	defer os.RemoveAll(dir)
	keyDir, err := os.MkdirTemp("", "")
	made.Check(err)
	defer os.RemoveAll(keyDir)
	disk, err := archive.OpenFolder(dir)
	made.Check(err)
	keyDisk, err := archive.OpenFolder(keyDir)
	made.Check(err)
	keys := archive.NewKeys(keyDisk, time.Now)

	text := func(n int) string {
		return fmt.Sprintf("courier record %d: delivered 20 February to R. Okafor, 14 Harbour Street, Flat %d, signed for", n, n)
	}
	var records []archive.Record
	var sealing, opening made.Times
	for n := 1; n <= disputes; n++ {
		start := time.Now()
		s, err := keys.Seal(fmt.Sprintf("D-%d", n), text(n))
		sealing = append(sealing, time.Since(start))
		made.Check(err)
		data, err := json.Marshal(s)
		made.Check(err)
		records = append(records, archive.Record{ID: fmt.Sprintf("e-%d", n), Subject: "event.disputes.evidence_text", Time: made.Year.Add(time.Duration(n) * time.Hour), Data: data})
	}
	made.Check(archive.Import(disk, "a measurement", time.Now(), records))
	find := func(id string) (s archive.Sealed) {
		for r, err := range archive.New(disk.Files(), 8).Read(ctx, made.Year, made.Year.AddDate(1, 0, 0)) {
			made.Check(err)
			if r.ID == id {
				made.Check(json.Unmarshal(r.Data, &s))
				return s
			}
		}
		made.Check(errors.New(id + " isn't in the archive"))
		return s
	}
	for n := 1; n <= disputes; n++ {
		s := archive.Sealed{}
		made.Check(json.Unmarshal(records[n-1].Data, &s))
		start := time.Now()
		got, err := keys.Open(s)
		opening = append(opening, time.Since(start))
		made.Check(err)
		if got != text(n) {
			made.Check(fmt.Errorf("D-%d has another text", n))
		}
	}
	slices.Sort(sealing)
	slices.Sort(opening)
	fmt.Printf("%d invented texts, each with a key of its own\n", disputes)
	fmt.Printf("  sealing the first text of a dispute, with its new key on the disk: %s\n", sealing)
	fmt.Printf("  opening a text:                                                    %s\n", opening)
	fmt.Println("  (the median, and the fastest and the slowest of 1,000)")

	backup, err := os.ReadFile(filepath.Join(keyDir, "D-17.key"))
	made.Check(err)
	fmt.Printf("\nD-17 before\n  Open: %s\n", said(keys, find("e-17")))
	start := time.Now()
	made.Check(keys.Erase("D-17"))
	fmt.Printf("\nD-17 after Erase, which took %s\n  Open: %s\n", made.Short(time.Since(start)), said(keys, find("e-17")))

	box := find("e-17").Box
	fmt.Printf("  the box in the archive: %d bytes, %s...\n", len(box), base64.StdEncoding.EncodeToString(box)[:32])
	files, hits := search(dir, "Flat 17,")
	fmt.Printf("  the text is found in %d of %d files of the archive\n", hits, files)
	entries, err := os.ReadDir(keyDir)
	made.Check(err)
	tried, opened := 0, 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".key") {
			continue
		}
		key, err := os.ReadFile(filepath.Join(keyDir, e.Name()))
		made.Check(err)
		tried++
		if _, err := open(key, box); err == nil {
			opened++
		}
	}
	fmt.Printf("  the other %d keys: %d of them open the box\n", tried, opened)
	fmt.Printf("  D-18: %s\n", said(keys, find("e-18")))

	got, err := open(backup, box)
	made.Check(err)
	fmt.Printf("\nWith D-17.key from a backup that was made before\n  the box: %q\n", got)
}

func said(k *archive.Keys, s archive.Sealed) string {
	text, err := k.Open(s)
	if err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprintf("%q", text)
}

func open(key, box []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	lock, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return "", err
	}
	text, err := lock.Open(nil, nil, box, nil)
	return string(text), err
}

// search looks for a text in all files, after taking the compression away.
func search(dir, text string) (files, hits int) {
	names, err := filepath.Glob(filepath.Join(dir, "*", "*.jsonl.gz"))
	made.Check(err)
	for _, name := range names {
		file, err := os.Open(name)
		made.Check(err)
		zip, err := gzip.NewReader(file)
		made.Check(err)
		all, err := io.ReadAll(zip)
		made.Check(err)
		file.Close()
		files++
		if bytes.Contains(all, []byte(text)) {
			hits++
		}
	}
	return files, hits
}
