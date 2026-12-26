# Accuracy audit — project-cli-tool

Chapter: `content/part-1/11-project-cli-tool.mdx` (Tier 3 — project chapter; light sweep. Internals/version claims only; application code not nitpicked.)

## Proofread pass updates (2026-12-25)

| # | Claim / Item | Verdict | Source / Verification (Go 1.27.4) | Status |
|---|---|---|---|---|
| P1 | `CentsToDisplay(-1499)` prose & comment said `$-14.99` while `fmt.Sprintf("%s$%d.%02d", sign, ...)` prints `-$14.99` (and all table outputs print `-$16.99`). | WRONG | Direct execution on Go 1.27.4 (`./txstat` and GoPlayground #4). | FIXED |
| P2 | `parse/parse_fuzz_test.go` (`FuzzParseCents`) and `parse/parse_test.go` drained `records` sequentially before `errs`, violating `parse.Stream`'s concurrent-drain contract; `FuzzParseCents` deadlocked live during fuzzing once inputs had >16 invalid lines (explaining the old `0/sec` fuzz log). | BUG (DEADLOCK) | Reproduced deadlock on Go 1.27.4 (`TestFuzzDeadlockRepro` timed out at `parse.go:46`; original `FuzzParseCents` stuck at `292/293` baseline); fixed both tests to drain `errs` concurrently and re-ran `go test -fuzz=FuzzParseCents -fuzztime=30s ./parse/` (410,993 execs, PASS). | FIXED |
| P3 | `GOMAXPROCS` claim (prior row 2): `go doc runtime.GOMAXPROCS` in Go 1.27.4 DOES list logical CPUs, CPU affinity mask, and Linux cgroup CPU quota (re-checked periodically) — so "CPU affinity" was accurate — BUT default `GOMAXPROCS` is floored at 2 on multi-core hosts, so a "one-CPU-quota environment" does not run with `GOMAXPROCS=1`. | IMPRECISE | `go doc runtime.GOMAXPROCS` (Go 1.27.4): "never set GOMAXPROCS less than 2 unless the logical CPU count or CPU affinity mask count are below 2." | FIXED |
| P4 | `int64` cents max claim (`$92.2 quadrillion`, prior row 6): `math.MaxInt64` = `9,223,372,036,854,775,807` cents = `$92,233,720,368,547,758.07` ≈ `$92.2 quadrillion`. (Prior audit row 6 had dropped 3 digits and wrote `$92.2 trillion`; chapter already had the right `$92.2 quadrillion`.) | Verified | Exact arithmetic (`math.MaxInt64 / 100`). | ALREADY FIXED |
| P5 | `sync.Map` explanation said "append-heavy workloads" and omitted that `sync.Map` doesn't synchronize multi-field `*Stats` updates. | IMPRECISE | `go doc sync.Map` (Go 1.27.4): optimized for write-once/read-many or disjoint keys. | FIXED |
| P6 | `stdin, stdout, stderr` Define said "the first two implement `io.Reader`/`io.Writer`" (implying `os.Stderr` doesn't implement `io.Writer`), and Exit code Define used nonexistent `txstat ledger verify && deploy.sh`. | IMPRECISE / INCONSISTENT | All three are `*os.File`; `os.Stdout` and `os.Stderr` implement `io.Writer`; `txstat` uses flags, not subcommands. | FIXED |
| P7 | Concurrency intro claimed "if we shard work by account"; actual worker pool spreads records across workers into per-worker maps and merges once at the end. | WRONG | Matches `aggregate.Run` implementation and `RuntimeStage` #2. | FIXED |
| P8 | `parse/parse.go` comment said `Wrap the error with context so the caller knows which line` without tracking line numbers. | MISLEADING | Updated comment to `which stage failed` (preserving CodeWalk #1 line count). | FIXED |
| P9 | Exercises 1–5: `filterByMinAmount`/`filterByType` did bare `out <- rec` without `select` on `ctx.Done()`; Exercise 3 called a 5-arg `report.Write` without showing the signature change; Exercise 4 mismatched prompt vs solution, miscounted 49 bytes as 48, and falsely claimed the goroutine would leak without `select`; Exercise 5 printed Unicode `"█"` instead of ASCII `"#"`. | BUGS / INACCURATE | Verified fixed Exercise 4 with `go test -v -race` (PASS in 0.07s, stops early with `context.DeadlineExceeded`) and Exercises 1–3, 5 with `go test -v -race`. | FIXED |
| P10 | Closing line said `Next: design patterns...` while actual Chapter 12 is `Command-Line Tools: flag, Cobra & TUIs` (matching line 302). | WRONG | Checked `content/part-1/12-command-line-tools.mdx`. | FIXED |
| P11 | Three `<RuntimeStage>` diagrams used default `width={760}` and wide value chips (`12–16` chars, overlapping at `step=96`) plus mixed gopher+chip collision in Stage 3's `merge` zone. | MOBILE / LAYOUT | Resized all 3 to `width={500}`, `height={400}`, shortened side-by-side chips to `<= 10` chars, kept gophers finishing in their own zones in Stage 3; verified all coordinates against `RuntimeStage.tsx`'s `slot()` math. | FIXED |
| P12 | All 5 `<GoPlayground>` programs, `<PredictLab>`, `<Lab>` starter (fails as expected) + fixed solution (`ALL CHECKS PASS` under `-race`), all 5 `<CodeWalk>` step line ranges, full `txstat` build & `go test -race -count=1 ./...`, `flag` `-h` (exit 0) / `-bogus` (exit 2), `signal.NotifyContext`, `wg.Go`, `testing/synctest`, `goroutineleak` profile. | Verified | Executed on Go 1.27.4 and checked `$GOROOT/src`. | Verified |

## Audit log (prior light sweep — REPORT ONLY)

| # | Claim (as written) | Verdict | Source (quoted) | Proposed fix (NOT applied) |
|---|---|---|---|---|
| 1 | (L457, L583, L698) `wg.Go` "new in Go 1.25" — calls Add(1)/Done() automatically. | CORRECT | go.dev/doc/go1.25: "The new `WaitGroup.Go` method makes the common pattern of creating and counting goroutines more convenient." | None. Correctly version-pinned. |
| 2 | (L696) "As of Go 1.25, Go's default `GOMAXPROCS` is container-aware: it considers logical CPUs, CPU affinity, and Linux cgroup CPU quota." | IMPRECISE | go.dev/doc/go1.25 names two 1.25 changes: cgroup CPU **bandwidth limit** (Linux) + **periodic re-check**; it does NOT list "CPU affinity" as a 1.25 GOMAXPROCS input. The container-aware claim itself is correct and the landmine ("defaults to NumCPU") is avoided. | Drop "CPU affinity" or hedge: "considers logical CPUs and the Linux cgroup CPU bandwidth limit (re-checked periodically)." Minor. |
| 3 | (L1055-1057 Callout) `testing/synctest` — "As of Go 1.25, the new `testing/synctest` package lets you run goroutines inside a fake clock where time advances only when all goroutines are blocked." | CORRECT | go.dev/doc/go1.25: "This package was first available in Go 1.24 under `GOEXPERIMENT=synctest`… The experiment has now graduated to general availability." + "the clock moves forward instantaneously if all goroutines in the bubble are blocked." GA in 1.25 is the right pin. | None. (Could note it was a 1.24 experiment, but "as of Go 1.25" for GA is accurate.) |
| 4 | (L744) `signal.NotifyContext` "is a thin wrapper introduced in Go 1.16." | CORRECT | pkg.go.dev/os/signal: NotifyContext "added in go1.16". | None. |
| 5 | (L980) test comment: "loop-variable capture is safe since Go 1.22". | CORRECT | go.dev/doc/go1.22: "Previously, the variables declared by a 'for' loop were created once and updated by each iteration. In Go 1.22, each iteration of the loop creates new variables, to avoid accidental sharing bugs." | None. |
| 6 | (L399) "An `int64` holding cents can represent every amount up to about $92 trillion without losing a single cent." | CORRECT | math.MaxInt64 = 9223372036854775807 cents ÷ 100 = $92,233,720,368,547.75 ≈ $92.2 trillion. Arithmetic checks out. | None. Also satisfies the "money as float anywhere = defect" landmine — chapter correctly uses int64 cents throughout. |
| 7 | (L690) Memory-model claim: "writes done by a goroutine before it sends on a channel happen-before the receive of that value." | CORRECT | go.dev/ref/mem: "A send on a channel is synchronized before the completion of the corresponding receive from that channel." The local-map-then-channel-send confinement pattern is genuinely race-free. | None. |
| 8 | (L744-748) `os/signal` internals: dedicated signal goroutine on a `sigqueue`; runtime catches signals in assembly (`sigtramp`); Windows maps SIGINT to `SetConsoleCtrlHandler`. | CORRECT (light) | Matches runtime os_signal / sigqueue design and os/signal Windows behavior. Not deeply re-derived (Tier 3); no confident-wrong mechanism. `sigtramp` is the real runtime symbol. | None. |
| 9 | (L234) flag package: accepts `-flag value`, `-flag=value`, `--flag value`; does NOT support combined single-letter flags `-abc`. POSIX-style. | CORRECT | Matches stdlib `flag` documented behavior (single/double dash equivalent; no bundling). | None. |
| 10 | (L230) Default `flag.CommandLine` uses `ExitOnError` → calls `os.Exit(2)` on parse failure. | CORRECT | stdlib `flag`: CommandLine is created with `ExitOnError`; on error it prints usage and calls `os.Exit(2)`. | None. |

## Summary

- Rows flagged: 1 (row 2 — IMPRECISE, "CPU affinity" not a Go 1.25 GOMAXPROCS input; minor).
- CORRECT (silent/listed): 9 of 10 audited claims fully correct.
- WRONG: 0. OUTDATED: 0. UNVERIFIABLE: 0.
- Money-as-float landmine: AVOIDED (int64 cents enforced at the type level). GOMAXPROCS landmine: AVOIDED.

Sources fetched:
- https://go.dev/doc/go1.25
- https://pkg.go.dev/os/signal
- https://go.dev/doc/go1.22

Frontmatter unchanged: yes (REPORT ONLY — no edits to chapter).
