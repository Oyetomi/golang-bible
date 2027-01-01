# Chapter 21, An Event Archive: claims

First pass, checked on 2026-12-25. "Read" means that the page was fetched and its words read directly.
"Run" means that a program of ours showed it, on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4,
PostgreSQL 17.6, nats-server v2.15.4, with other programs running.

## Quotes
| Quote in the chapter | Source, read |
|---|---|
| "That specification requires that the action of the function be atomic." | pubs.opengroup.org/onlinepubs/9799919799/functions/rename.html (POSIX.1-2024), Rationale. "That specification" is the C standard's `rename`, as the page extends it |
| "Even within the same directory, on non-Unix platforms Rename is not an atomic operation." | pkg.go.dev/os#Rename; also `go doc os.Rename`, go1.27.4 |
| "Calling fsync() does not necessarily ensure that the entry in the directory containing the file has also reached disk." | man7.org/linux/man-pages/man2/fsync.2.html, man-pages 6.20 |
| "often due to directory operations not being flushed" | Pillai et al., *All File Systems Are Not Created Equal*, OSDI 2014: "for 7 of the 11 applications, durability guarantees users likely expect are not met, often due to directory operations not being flushed" |
| "impractical" | sqlite.org/testing.html, 3.3: "It is impractical to do crash testing using real power failures, of course, and so crash testing is done in simulation." |
| "a large body of water in a more natural state" | jamesdixon.wordpress.com/2010/10/14/pentaho-hadoop-and-data-lakes/. The chapter paraphrases the bottled water |
| "an open source, column-oriented data file format designed for efficient data storage and retrieval" | parquet.apache.org/docs/overview/ |
| "must be able to be sanitized" | NIST SP 800-88r2 (September 2025), 3.2.3: "ISO/IEC 27040 further specifies that all copies of the target cryptographic keys must be able to be sanitized." |
| "Amazon S3 never adds partial objects" | docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html |

## Files and disks
| Claim | How we know |
|---|---|
| `rename` over an existing file replaces it | POSIX page above: "if the directory entry named by new exists, it shall be removed and old renamed to new"; `go doc os.Rename` |
| Between two file systems a rename fails | POSIX page, error EXDEV, read |
| `Write` returns before the content is on the disk | fsync(2), read |
| On macOS `fsync` doesn't empty the drive's own memory, and Go's `File.Sync` asks for that with `F_FULLFSYNC` | Go source, `internal/poll/fd_fsync_darwin.go`, go1.27.4, read |
| A gzip file ends with a checksum and its length | RFC 1952, 2.3.1: CRC32 and ISIZE |
| JSON lines: one JSON value on each line, `.jsonl`, `.jsonl.gz` | jsonlines.org, read |
| Version 7 UUIDs sort by time | RFC 9562, 5.7; `go doc uuid.NewV7` |
| `json.RawMessage` keeps the content and loses the spaces between its parts | Run: a trial program, not kept. Numbers keep their digits, and `<` stays with `SetEscapeHTML(false)` |

## Data
| Claim | Source, read |
|---|---|
| A long query keeps old row versions from being cleaned away | postgresql.org/docs/17/routine-vacuuming.html, 24.1.2: "the row version must not be deleted while it is still potentially visible to other transactions" |
| "Group commit": many transactions in one write to the disk | postgresql.org/docs/17/runtime-config-wal.html, `commit_delay`: "allowing a larger number of transactions to commit via a single WAL flush" |
| A listener gets at most 1,000 unanswered messages | Chapter 16's claims (`MaxAckPending`); run: `out/ch21/writer.txt`, where batches of 1,000 never fill |
| Data lake: raw data in the form in which it came | learn.microsoft.com/azure/architecture/data-guide/scenarios/data-lake: "holds large volumes of data in its native, raw format" |
| Data warehouse: made for analysis, in tables, cleaned first | aws.amazon.com/what-is/data-warehouse/: "requires that the data be organized in a tabular format" |
| Event time and processing time | beam.apache.org/documentation/basics/ |
| Small files make queries slow | Amazon Athena, *Data optimization techniques*: "Datasets that consist of many small files result in poor overall query performance." |
| DuckDB works best with 100,000 to 1,000,000 rows in a row group | duckdb.org/docs/2.0/guides/performance/file_formats.html |
| DuckDB takes `.gz` from the file's name, and reads folders called `name=value` as a column and skips those that don't match | duckdb.org/docs/2.0/data/json/loading_json.html and /data/partitioning/hive_partitioning.html; run: `out/ch21/questions.txt` |

## Erasing
| Claim | Source |
|---|---|
| AES-GCM with a random nonce: at most 2^32 texts with one key | NIST SP 800-38D, 8.3, read; `go doc cipher.NewGCMWithRandomNonce` |
| "Cryptographic erase"; a warning that ciphertext that lies there for decades may become readable | NIST SP 800-88r2, 3.2 and 3.2.2, read |
| GDPR article 17 and its exceptions; courts and regulators haven't all said the same about destroyed keys | `audit/claims/auditability-compliance.md`; nothing was added |
| `Remove` doesn't overwrite the bytes | unlink(2) on macOS, read: the resources "are reclaimed". It says nothing about overwriting |

## Measured (`modules/track-disputes/out/ch21`)
Every number in the chapter is in `size.txt`, `questions.txt`, `writer.txt`, `kill.txt`, `erase.txt`, `lag.txt` or `story.txt`. `size` and `questions` were taken again on 31 December 2026, because the events have other names and more fields now. That was three runs. In the first two, other programs came and went, and the time for "every day, 1 at the same time" was 6.9 and 9.8 s. The third is in the file. `writer`, `kill` and `erase` are from 25 December, with the older and somewhat shorter events. All events, disputes,
names and addresses in them are invented (`_measure/ch21/made`). DuckDB v2.0.1 was the official program for macOS from its release
page on GitHub; its SHA-256 was the one that the release gives (7809dc1e…556aa). It isn't part of the repository.

## Not checked
- A real power cut. `save` and `Merge` are tested with a pretended disk, and `kill -9` only ends the program.
- Windows and Linux. `SyncFolder` does nothing on Windows, because it has no such call for a folder.
