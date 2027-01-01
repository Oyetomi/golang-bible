# Claims: chapter 27, Files, Quotes and Other People's Services (`/track-disputes/files-and-services`)

All pages were opened and read on 31 December 2026. The tax service, its places and rates, the prices, Farah's decision and all
merchants are invented. The tables are our own summaries. The code, the drawings and the lab are ours.

## Quotes
| Quote | Source |
|---|---|
| "shall remain visible to other threads throughout the renaming operation" (and refers to the old or the new file) | POSIX.1-2024, [rename](https://pubs.opengroup.org/onlinepubs/9799919799/functions/rename.html) |
| "Even within the same directory, on non-Unix platforms Rename is not an atomic operation." | Go 1.27.4, `go doc os.Rename` |
| "either the old data or the new data, but never partial or corrupt data" | [Amazon S3 user guide](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html), data consistency model |
| retries are "selfish" | Amazon Builders' Library, [Timeouts, retries, and backoff with jitter](https://aws.amazon.com/builders-library/timeouts-retries-and-backoff-with-jitter/) |

## Other claims
| Claim | Source |
|---|---|
| `Retry-After` is a number of seconds or a date | RFC 9110, 10.2.3 |
| `os.WriteFile` empties the file, writes and closes, and isn't one step | `go doc os.WriteFile`; our experiment in stop 2 |
| A rename across drives fails | `go doc os.Rename` ("OS-specific restrictions may apply when oldpath and newpath are in different directories"); POSIX: EXDEV |
| Midnight UTC is 14:00 of the day before in Honolulu | the time zone database, and the solution of exercise 3, which was run |
| `time.Date` accepts days beyond the end of a month | `go doc time.Date` |
| PostgreSQL's `bytea` holds binary data in the row's transaction | [Binary Data Types](https://www.postgresql.org/docs/17/datatype-binary.html) |

## Measurements (`sh modules/track-disputes/measure.sh 27`, output in out/ch27/)
| Number | File |
|---|---|
| The week of the quote | quote.txt |
| 41 of 82 and 0 of 154 | the program in stop 2, run on 31 December 2026 on an Apple M1 (go 1.27.4). It has no recorded file, because the text asks the reader to run it |
| 200 kills in four ways | kills.txt. The kills are random, so the numbers differ from run to run; the zeros don't |
| 1,000 programs come back | crowd.txt, simulated clock |
| 5,000 merchants in 50 places | away.txt, simulated clock; the last two rows change by a few seconds because the pauses are random |
| The month with a service that goes away | month.txt |
