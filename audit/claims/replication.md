# Accuracy audit — 20-replication

Database-internals / distributed-systems audit of `content/part-2/20-replication.mdx`.
Verified against the DDIA / distributed-systems canon and primary docs (Postgres WAL,
Jepsen/consistency-model references, quorum literature, Go stdlib). REPORT ONLY — no
content file was edited.

Only touched/flagged rows below; every other falsifiable claim in the chapter was
checked and confirmed CORRECT (count at bottom).

| # | Claim (as written) | Verdict | Source (quoted) | Proposed action (NOT applied) |
|---|---|---|---|---|
| 1 | "Synchronous: the leader waits until at least one follower confirms… Asynchronous: the leader ACKs the client immediately… Most systems run **semi-synchronous**: one follower synchronous, the rest async." | CORRECT | DDIA ch.5 canon; matches the standard sync/async/semi-sync taxonomy. | Leave. |
| 2 | "Postgres exposes this exact knob (`synchronous_commit`, `synchronous_standby_names`)." | CORRECT | postgresql.org/docs/current/runtime-config-wal: "`synchronous_commit`… Valid values are `remote_apply`, `on` (the default), `remote_write`, `local`, and `off`"; works with `synchronous_standby_names`. Set `on`/`remote_apply` + standby names ⇒ leader waits for standby. | Leave. |
| 3 | "the leader confirms to the client NOW — before the followers have the change" (async); "if the leader dies before a follower caught up, those last writes are **gone**" | CORRECT | DDIA canon: async ⇒ unbounded lag + possible loss of acknowledged writes on failover. | Leave. |
| 4 | Failover dangers: (1) async promotion drops the dead leader's last acked writes; (2) zombie old leader ⇒ **split-brain** (two leaders); fix via **fencing** (a token / election term that locks out the old leader). | CORRECT | DDIA "Handling Node Outages / Problems with failover" — names data loss, split-brain, and fencing tokens precisely. | Leave. |
| 5 | "**Replication lag** is the delay between a write applied on the leader and reaching a follower… **Eventual consistency** is the promise that *if writes stop, all replicas eventually converge*… says nothing about *when*." | CORRECT | DDIA: eventual consistency = convergence with no time bound. | Leave. |
| 6 | **Read-your-writes**: "route a user's reads to the leader for a short window after they write." | CORRECT | en.wikipedia.org/wiki/Consistency_model: "A value written by a process… will always be available to a successive read… by the same process." | Leave. |
| 7 | **Monotonic reads**: "pin each user to one replica so they never see older data than they already saw." | CORRECT | jepsen.io/consistency/models/monotonic-reads: "reads cannot go backwards"; Wikipedia: "any successive read… will always return that same value or a more recent value." Pinning to one replica is the canonical fix. | Leave. |
| 8 | **Consistent prefix**: "You see an effect before its cause… Happens when related writes land on followers out of order. Fix: keep causally-related writes in the same partition/order." | CORRECT | DDIA "Consistent Prefix Reads" — same definition and same fix (causally-related writes to same partition). | Leave. |
| 9 | "**W + R > N** guarantees the read and write sets **overlap by at least one**." (+ "pure pigeonhole") | CORRECT | en.wikipedia.org/wiki/Quorum_(distributed_computing): "Vw + Vr > V… ensures that a read quorum contains at least one site with the newest version." Pigeonhole framing is exactly right. | Leave. |
| 10 | "a strict quorum is **not** the same as **linearizability**… edge cases break it (partial writes, reads concurrent with writes, recovery from stale snapshots). Quorums give *probably fresh, usually*… for linearizability you reach for consensus (Raft/Paxos)." | CORRECT | DDIA "Limitations of Quorum Consistency" lists these exact edge cases; Wikipedia consistency-model: quorum/eventual is strictly weaker than linearizability. Unusually well-stated. | Leave. |
| 11 | "QuickCheck N=5, W=3 → smallest R that guarantees overlap is **R=3**" (3+R>5 ⇒ R>2 ⇒ R=3) | CORRECT | Arithmetic over W+R>N (claim #9). | Leave. |
| 12 | **Multi-leader** "typically one leader per data center… offline editing then syncing is multi-leader"; **Leaderless** "Dynamo-style — Cassandra, **DynamoDB**." | IMPRECISE (minor) | DDIA groups Dynamo, Riak, Voldemort, **Cassandra** as leaderless; it explicitly notes **Amazon DynamoDB is NOT the same as Dynamo** and "uses a single-leader replication" internally for its tables despite the shared lineage. Listing DynamoDB under "leaderless" is the common-but-loose grouping (DDIA itself lists "Cassandra, Riak, Voldemort"; DynamoDB is managed and not classic client-coordinated leaderless). | Optional: swap "DynamoDB" → "Riak/Voldemort" or hedge to "the Dynamo-paper lineage (Cassandra, Riak; Amazon's Dynamo)". Defensible as-is; not a hard error. |
| 13 | "**Last-writer-wins** … attaching a **timestamp** to every write and keeping the latest; the others are **discarded** (silently) … fatal for money." | CORRECT | DDIA "Last write wins (discarding concurrent writes)": LWW "achieves… convergence at the cost of durability" and "even discards writes that are not concurrent" — i.e. silent data loss. | Leave. |
| 14 | "**Version vector** … one counter per replica … comparing tells you whether one write *happened before* another or whether they were truly **concurrent**." | CORRECT | DDIA "Version vectors" — counters per replica; compare to distinguish happened-before vs concurrent. (Chapter correctly uses *version vector*, not the narrower per-key "version number".) | Leave. |
| 15 | "design conflicts out: single-leader removes them by construction; append-only/event-sourced turns overwrites into additions; CRDTs (counters/sets) merge in any order." | CORRECT | DDIA "Automatic Conflict Resolution / CRDTs": commutative structures make order irrelevant; event-sourcing/append-only avoids overwrite conflicts. | Leave. |
| 16 | Exercise-2 claim: "`fv > lv` should be impossible under single-leader replication" (followers only replay the leader's ordered log; ahead ⇒ split-brain). | CORRECT | Follows from single-leader's single-ordering authority (DDIA). | Leave. |
| 17 | Code comment: "(Go 1.25's wg.Go combines Add+go+Done into one call)" | CORRECT | pkg.go.dev/sync#WaitGroup.Go: "Added in go1.25.0… Go calls f in a new goroutine and adds that task to the WaitGroup. When f returns, the task is removed." | Leave. |
| 18 | "This is how Postgres, MySQL, and most SQL databases replicate by default" (single-leader). | CORRECT | DDIA: single-leader is the default of "PostgreSQL, MySQL… and others." (Postgres physical/streaming replication is leader→standby.) | Leave. |

## Tally
- Rows examined/flagged here: 18
- WRONG: 0
- OUTDATED: 0
- IMPRECISE: 1 (#12 — "DynamoDB" listed as leaderless; minor, defensible)
- UNVERIFIABLE: 0
- CORRECT (silently confirmed across the chapter, incl. the rows above marked CORRECT): the chapter is technically clean. Roughly 17 distinct load-bearing claims confirmed against sources; ~1 minor imprecision.

**Worst finding:** #12 — classifying **DynamoDB** as "leaderless (Dynamo-style)". DDIA's leaderless examples are Cassandra/Riak/Voldemort, and DDIA explicitly cautions that Amazon DynamoDB ≠ the Dynamo paper and is not client-coordinated-leaderless. This is the common loose grouping, not a true mechanical error — recommend a one-word hedge, not a fix flag. No `{/* ACCURACY */}` flag warranted.

## Sources fetched (this chapter)
- https://www.postgresql.org/docs/current/runtime-config-wal.html
- https://en.wikipedia.org/wiki/Quorum_(distributed_computing)
- https://jepsen.io/consistency/models/monotonic-reads
- https://en.wikipedia.org/wiki/Consistency_model
- https://pkg.go.dev/sync#WaitGroup.Go

Frontmatter unchanged: yes (report-only; no file edited).

## Proofread pass updates (2026-12-26)

*Note: The table above audited an earlier pre-rebuild version of `20-replication.mdx` (its only flagged minor imprecision, #12 "DynamoDB" under leaderless, was ALREADY FIXED in the rebuild, which now lists "Amazon's Dynamo, Cassandra, Riak"). The table below records claims checked and fixed in the current rebuilt Postgres 17 + Redis 8.10 cinema-booking chapter.*

| # | Claim / Item | Verdict | Source / Verification | Status |
|---|---|---|---|---|
| P1 | `pg_basebackup ... -C -S replica1` prose claimed "`-S replica1` creates a replication slot" (lines 99 & 123). | IMPRECISE / WRONG | PostgreSQL 17 `pg_basebackup` docs: `-S slotname` only names/uses an existing slot; `-C` (`--create-slot`) together with `-S` creates it. | FIXED (`-C -S replica1` creates (`-C`) and uses (`-S`) the slot; added `max_slot_wal_keep_size` caution). |
| P2 | `psql replica -c "ALTER SYSTEM SET recovery_min_apply_delay = '300ms'"; stale -n 50` omitted config reload. | WRONG (missing step) | PostgreSQL 17 `ALTER SYSTEM` & `recovery_min_apply_delay` docs (`sighup` context): `ALTER SYSTEM` only writes `postgresql.auto.conf`; `SELECT pg_reload_conf()` (in a separate `-c` outside any transaction block) is required for it to take effect. | FIXED (added `-c "SELECT pg_reload_conf()"`). |
| P3 | `recovery_min_apply_delay` delays only commit WAL records while earlier row-insert WAL records replay immediately (explaining why reading `pg_current_wal_lsn()` inside the transaction still yielded 50/50 stale reads). | CORRECT | PostgreSQL 17 `recovery_min_apply_delay` docs: "The delay occurs only on WAL records for transaction commits. Other records are replayed as quickly as possible..." | Verified |
| P4 | `synchronous_commit` levels (`off`, `local`, `remote_write`, `on`, `remote_apply`), per-transaction setting, `synchronous_standby_names` (`*`, `ANY 1 (a, b)`, `FIRST 1 (a, b)`), default `application_name` = `walreceiver`. | CORRECT | PostgreSQL 17 `runtime-config-wal` and `runtime-config-replication` docs. | Verified (added brief note on 5th level `off` in Stop 4 and `synchronous_standby_names` condition in UnderTheHood). |
| P5 | `statement_timeout = '3s'` does not abort a commit waiting in `SyncRepWaitForLSN`, and `pg_cancel_backend` returns `WARNING: canceling wait for synchronous replication due to user request` after local commit. | CORRECT | PostgreSQL 17 `SyncRepWaitForLSN` / `RecordTransactionCommit` behavior (commit wait occurs after statement execution and local WAL commit). | Verified |
| P6 | `pg_stat_replication` (`replay_lag` becomes NULL when idle), `pg_wal_lsn_diff(pg_current_wal_lsn(), replay_lsn)`, `pg_last_xact_replay_timestamp()`, `pg_promote()`, `pg_is_in_recovery()`. | CORRECT | PostgreSQL 17 System Administration & Monitoring Statistics docs. | Verified (glossed `pg_is_in_recovery()` in Stop 5 prose). |
| P7 | `WAL` record header (`xl_prev`, `xl_xid`, `xl_tot_len`, `xl_crc`, `xl_rmid`), `full_page_writes` (8 KB page image after checkpoint, default `on`), logical replication (`pgoutput`), physical coupling (same major version and layout). | CORRECT | PostgreSQL 17 WAL internals & logical replication docs. | Verified (expanded `WAL`, `LSN`, `CRC`, `fsync`, `checkpoint` on first use). |
| P8 | "three Redis 8.10 containers" in lab bench. | CORRECT | Docker Hub / Redis 8 release timeline (Redis 8.10 released July 2026). | Verified |
| P9 | Leaderless quorum `R + W > N` stated without noting limitations (sloppy quorums, concurrent writes, partial failed writes) vs linearizability. | IMPRECISE (simplified) | DDIA Ch.5 "Limitations of Quorum Consistency". | FIXED (added concise parenthetical noting completed writes on same N nodes, sloppy quorums, and weaker-than-linearizability boundary). |
| P10 | `repl/quorum/quorum.go` comment called `Clock` a "vector clock" while all prose/code/Lab called it a "version vector". | INCONSISTENT | DDIA Ch.5 "Version vectors" distinguishes version vectors (replica state) from vector clocks. | FIXED (aligned comment to "version vector"). |
| P11 | Apache Cassandra resolves conflicts by timestamp per column (LWW) by default and uses Paxos lightweight transactions for conditional writes. | CORRECT | Apache Cassandra docs (LWT / Paxos & timestamp-based LWW). | Verified |
| P12 | `<CodeWalk>` line ranges (`18-34`, `39-51`, `52-65`, `66-73`, `74-81`, `82-90`), `stale` excerpt (`lines 41–65`), and `quorum.go` fence line headers (`1–21`, `23–41`, `43–70`, `72–118`, `120–142`). | CORRECT | Line-counted directly against fenced blocks in `20-replication.mdx`. | Verified |
| P13 | `<Lab>` ("Quorums and Version Vectors") Check 2 used identical `Value: "alice"` for `alice1` and `alice2` (so a backwards `latest` keeping stale versions passed), Check 4 gave live node `delay: 0` (so `took > 200ms` couldn't catch missing early bailout), and Hint 2 wrote `compare(v, o)` instead of `compare(v.Clock, o.Clock)`. | BUG (verification gap + hint typo) | Reproduced with Go 1.27.4 (`go run .` in temp dir): buggy implementation passed original checks, fails updated checks; starter fails, working solution prints `ALL CHECKS PASS`. | FIXED |
| P14 | Prior audit #12 ("DynamoDB" listed as leaderless). | ALREADY FIXED | Current chapter lists "Amazon's Dynamo, Cassandra, Riak". | ALREADY FIXED |
| P15 | Undefined jargon on first use (`Toxiproxy`, `Patroni`, `read repair` vs `anti-entropy`, `siblings`). | POLISH | Added brief plain-English inline glosses on first use. | FIXED |
