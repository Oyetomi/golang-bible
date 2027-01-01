# Claims: chapter 20, Read Models Fed by Events (`/track-disputes/event-read-models`)

Checked on 31 December 2026. Ana's sheet, the school, the tennis club, the shop, the library, the gym, the pizza service and the
airport are invented. Ten minutes and 48 hours in `needs` are our own choice, and so is the limit of a second for `WaitFor`.

## Claims
| Claim | Source |
|---|---|
| `INSERT … ON CONFLICT … DO UPDATE … WHERE` inserts, changes or leaves a row in one statement; `EXCLUDED` is the row that was to be inserted | [INSERT](https://www.postgresql.org/docs/17/sql-insert.html), and run in step 20-1 |
| A second writer waits for the row and then checks the `WHERE` again | [Transaction isolation](https://www.postgresql.org/docs/17/transaction-iso.html); and 40 goroutines on one row, 20 times, always left the newest |
| `LOCK TABLE … IN SHARE ROW EXCLUSIVE MODE` lets one session through at a time and doesn't stop readers | [Explicit locking](https://www.postgresql.org/docs/17/explicit-locking.html) |
| A listener with a new name begins with the first event that the stream still has | JetStream's default for a consumer; run in the test `TestNewEditionOfTheBoard` |
| An event that's put aside counts as finished for `Done` | our own code: the message is acknowledged after the letter is in `DEAD` (chapter 16) |
| The broker keeps events for 90 days | the stream's settings in internal/messaging |
| `nats consumer rm` exists | [natscli](https://github.com/nats-io/natscli/blob/main/cli/consumer_command.go) |

## Measurements (`sh modules/track-disputes/measure.sh 20`, output in out/ch20/)
| Number | File |
|---|---|
| From a change to the board: median, slowest, the rush of 1,000, and who doesn't see the own change after 0 to 100 ms | stale.txt |
| Wrong answers while the board is made again: 34, 35 and 0 percent; 200 of 200 rows with a false alarm; about 11,000 events per second | change.txt. A run before, on a busier Mac, gave 38, 39 and 0 percent and 6,000 per second |
| About a minute for 600,000 events | worked out from change.txt, not run |
| About 600 lines | `wc -l` on internal/board, board.go, boardnews.go, tellmoney.go, standing.go, done.go and the migration, without tests |

## Checked by running
- The answer of `GET /board?needs` comes from the test `TestBoard`. Only the line breaks are ours.
- The solutions of exercises 3 and 4 ran inside the program, against PostgreSQL and NATS.
- The lab: the starter fails, our answer passes, and seven answers that are half right are caught.
