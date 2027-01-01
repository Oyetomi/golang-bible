# Claims: chapter 22, Sagas, Choreography and Process Managers (`/track-disputes/process-managers`)

All pages were opened and read on 31 December 2026. Acme, Ana, Ben, the dates, the amounts, the flooded shop, the trip, the wedding
and the library are invented. The tables are our own summaries. The code, the drawings and the lab are ours.

## Claims
| Claim | Source |
|---|---|
| The word saga is from 1987, by Hector Garcia-Molina and Kenneth Salem, about transactions that hold a database's resources for long | [Sagas](https://www.cs.cornell.edu/andru/cs711/2002fa/reading/sagas.pdf), SIGMOD 1987 |
| A saga's transactions are finished one by one, and compensating ones make them good | the same paper; [Saga](https://microservices.io/patterns/data/saga.html) at microservices.io |
| The name process manager is from Enterprise Integration Patterns | [Process Manager](https://www.enterpriseintegrationpatterns.com/patterns/messaging/ProcessManager.html), Hohpe and Woolf |
| Choreography and orchestration as opposites | microservices.io, the same page |
| `time.AfterFunc` runs the function in its own goroutine | `go doc time.AfterFunc`, Go 1.27.4 |
| SKIP LOCKED passes over locked rows, suits tables that are used like a queue, and gives an inconsistent view for general work | PostgreSQL 17, [SELECT](https://www.postgresql.org/docs/17/sql-select.html), The Locking Clause |
| NOT VALID checks new rows only; VALIDATE CONSTRAINT reads the old ones and lets others write meanwhile | PostgreSQL 17, ALTER TABLE; measured in chapter 4 |
| Temporal keeps state and clocks, and restricts what workflow code may do | the book's own appendix chapter 51 |

## Measurements (`sh modules/track-disputes/measure.sh 22`, output in out/ch22/)
| Number | File |
|---|---|
| 3,000 rounds and random kills, four ways | kills.txt. The kills are random, so the numbers differ from run to run (a second run gave 1,716, 25, 19 and 0); only the zeros stay |
| 500 chases behind one that fails | line.txt |
| 141, 134 and 141 microseconds for a look | look.txt; other programs were running. In a quieter run it was 87, 93 and 97 |
| "about 12 seconds of work in a whole day" | 86,400 looks of 0.141 ms |
| About 340 lines, and 460 of tests | `wc -l` on internal/chase, 31 December 2026 |
| The outputs of the two playgrounds | run on 31 December 2026, go 1.27.4, both with -race |

## Checked by running
- Exercise 2's `Extend` was compiled into package chase and tested: old end, new reminder, new end.
- The lab: the starter fails, our answer passes, and five half-right answers are each caught with their own message.

## Step 6 (2026-12-31)

- D-1's week: `out/ch22/week.txt`, printed by `TestOneWeek` with the real program, Postgres, the local bus and the fake card network.
- "the news of the last 90 days": the stream `EVENTS` keeps 90 days (chapter 15), and a new consumer starts at the beginning (chapter 18).
- "another 180": `wc -l` of `deadlines.go`, `orders.go` and `run.go`, 183 lines.
