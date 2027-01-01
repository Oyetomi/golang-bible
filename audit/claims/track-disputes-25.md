# Claims: chapter 25, Capstone: Correct While Things Die (`/track-disputes/disputes-capstone`)

All pages were opened and read on 1 January 2027. Acme, Ana, Ben, Dele, the dates, the amounts, the pizza, the cinema, the library and
the parcel station are invented. The code, the drawings and the lab are ours.

## Claims
| Claim | Source |
|---|---|
| Jepsen counts three results, `:ok`, `:fail` and `:info`, and uses the last one "if we're not sure" | [Jepsen's tutorial, part 3](https://github.com/jepsen-io/jepsen/blob/main/doc/tutorial/03-client.md) |
| Safety and liveness; every property is the intersection of one of each | Alpern and Schneider, [Defining Liveness](https://www.cs.cornell.edu/fbs/publications/DefLiveness.pdf), 1985 |
| The operating system's cache, the disk's own cache, `fsync_writethrough` on macOS | PostgreSQL 17, [Reliability](https://www.postgresql.org/docs/17/wal-reliability.html) |
| A killed PostgreSQL leaves shared memory behind, and the next start repairs the data from the log | PostgreSQL 17, [Shutting Down the Server](https://www.postgresql.org/docs/17/server-shutdown.html); seen here with `ipcs -m` |
| NATS syncs every two minutes by default, and can sync after every message | nats-server v2.15.4, `server/filestore.go` (`defaultSyncInterval`) and `server/opts.go` (`sync_interval`, `always`) |
| A NATS that loses its power can lose messages with a receipt, also several brokers together | [Jepsen: NATS 2.12.1](https://jepsen.io/analyses/nats-2.12.1) |
| LazyFS forgets what wasn't synced | the same report |
| Nothing in n tries: less often than 3 in n, with 95 percent certainty | [Rule of three](https://en.wikipedia.org/wiki/Rule_of_three_(statistics)); worked out: 1 - 0.05^(1/219) = 1.36 % |
| 0.98^219 is about 1 percent | worked out: 0.01198 |

## Measurements (`sh modules/track-disputes/measure.sh 25`, output in out/ch25/)
| Number | File |
|---|---|
| The three runs of 60 seconds: disputes, kills, unclear answers, messages, letters | `exam-1.txt`, `exam-2.txt`, `exam-3.txt` |
| 1,434 disputes, 219 kills, 10,705 messages, 1,529 unclear answers, one letter of 3,867 twice | sums of these three |
| How long nobody could work: 9, 7, 361 and 395 ms (the middle one of three medians); longest 163, 38, 1,188 and 1,424 ms | the same three |
| The program that says "sent" too early: 46 disputes, 7 kills, 24 + 9 + 6 breaches | `hasty.txt` |
| The broker's disk is gone, no repair: in 23 of 40 disputes, the merchant never hears how it ended | `lostdisk.txt` |
| The same with `Again`: nothing broken, 264 messages sent once more, no letter twice | `repaired.txt` |
| "In our first try" (a day of one second, 2.4 seconds without a database, one notice left) | seed 13 with the first version of the exam, 2.364 s; the output wasn't kept in the repo |
| "At first, nothing happened" (disk lost, mail server up) | first version of `TestLostDisk` with `-norepair`, all eight kept; not kept in the repo |
| "On a slow one … the same exam failed again" | GitHub's machine, 1 January 2027 (`TestLostDisk` with days of a fixed length), and five of five runs here on the efficiency cores (`taskpolicy -b`) |
| "in four runs of eight" (an old order from round 1), and none after the correction | `TestLostDisk` with the seeds 3 to 10 on 1 January 2027, before and after `d.Round() > 1` in `passEvidenceOn`; a fifth run failed because files of the archive were being merged, and the reader now waits between its tries |
