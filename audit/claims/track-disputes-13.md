# Claims: chapter 13, CQRS: Commands, Queries and a First Read Model (`/track-disputes/cqrs`)

All outside pages were opened and read on 31 December 2026. Meridian, Acme Coffee (M-4), Ana, Ben, Farah, D-17, the 200,000-dispute dataset, the clinic waiting room, and the bike repair queue lab are invented. All code and diagrams are ours.

## Quotes
| Quote | Source |
|---|---|
| "At its heart is the notion that you can use a different model to update information than the model you use to read information." | Martin Fowler, [CQRS](https://martinfowler.com/bliki/CQRS.html), 14 July 2011 |
| "may share the same database, in which case the database acts as the communication between the two models." | same |
| "Despite these benefits, you should be very cautious about using CQRS. Many information systems fit well with the notion of an information base that is updated in the same way that it's read, adding CQRS to such a system can add significant complexity." | same, "When to use it" |
| "only on specific portions of a system (a BoundedContext in DDD lingo) and not the system as a whole." | same, "When to use it" |
| "reduces the size of the index, which will speed up those queries that do use the index" / "will also speed up many table update operations because the index does not need to be updated in all cases." | PostgreSQL 19 Documentation, [11.8. Partial Indexes](https://www.postgresql.org/docs/current/indexes-partial.html) |

## Other claims
| Claim | Source |
|---|---|
| Fowler credits Greg Young as the first person he heard describe CQRS | Martin Fowler, [CQRS](https://martinfowler.com/bliki/CQRS.html), 14 July 2011 |
| PostgreSQL's planner uses a partial index only when the query's `WHERE` clause implies the index predicate | PostgreSQL 19 Documentation, [11.8. Partial Indexes](https://www.postgresql.org/docs/current/indexes-partial.html) and confirmed by `EXPLAIN` in `out/ch13/worklist.txt` |
| Watermill's command/event processor model is already covered in Part 3 chapter 8 | `content/part-3/08-watermill.mdx` (`/part-3/watermill`) |

## Measurements (`sh modules/track-disputes/measure.sh 13`, output in `modules/track-disputes/out/ch13/worklist.txt`)
Apple M1, 8 cores, macOS 26.3.1, go1.27.4, PostgreSQL 17, 2026-12-31, 1-minute load 4.33.
| Number | File |
|---|---|
| Seeded 200,000 disputes (10,000 open, 190,000 closed) across 200 merchants in 1.977s | `out/ch13/worklist.txt` |
| Staff worklist page 1 (50/50): via aggregates median 25.41 ms (range 24.15–28.70 ms, alloc 15.6 MiB) vs read model median 0.29 ms (range 0.25–0.42 ms, alloc 0.051 MiB), 7 runs | `out/ch13/worklist.txt` |
| Merchant M-4 worklist page 1 (50/50): via aggregates median 13.23 ms (range 12.27–15.54 ms, alloc 1.70 MiB) vs read model median 0.32 ms (range 0.23–0.38 ms, alloc 0.049 MiB), 7 runs | `out/ch13/worklist.txt` |
| Deep page 100 (after 5,000 open rows): `OFFSET 5000 LIMIT 50` median 0.81 ms (range 0.77–0.85 ms) vs keyset cursor median 0.30 ms (range 0.26–0.33 ms), 7 runs | `out/ch13/worklist.txt` |
| `EXPLAIN` plans: `Index Scan using disputes_worklist_due_idx` (staff) and `Bitmap Index Scan on disputes_worklist_open_idx` (M-4) | `out/ch13/worklist.txt` |
| Storage sizes (`pg_relation_size`): `disputes` 91 MB (94,961,664 bytes), `disputes_worklist_open_idx` 448 kB (458,752 bytes), `disputes_worklist_due_idx` 416 kB (425,984 bytes), `disputes_full_merchant_opened_idx` 6,184 kB (6,332,416 bytes) | `out/ch13/worklist.txt` |
| CQRS decorator overhead (10,000 in-memory `Get` calls, 5 runs): direct `Service.Get` median 152 ns/op (range 149–154 ns) vs decorated `App.Get` (Log+Metrics) median 1,025 ns/op (range 1,012–1,071 ns) | `out/ch13/worklist.txt` |
