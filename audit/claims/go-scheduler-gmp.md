# Accuracy audit — go-scheduler-gmp

Tier-1 internals chapter (`content/part-2/05-go-scheduler-gmp.mdx`). Proofread pass applied (2026-12-25) against Go 1.27.4; prior report-only audit table (originally against Go 1.24.0 before the chapter's Go 1.27 rebuild) preserved below.

## Proofread pass updates (2026-12-25)

| Claim / Area | Verdict | Source / Verification (Go 1.27.4) | Status |
|---|---|---|---|
| All 6 prior flagged findings (pre-1.4 stack size 8 KB vs 4 KB, `/sched/goroutines:goroutines` & `/sched/latencies:seconds` version attribution, Go 1.1 Vyukov work-stealing vs Go 1.14 async preemption, sysmon 10 ms preemption threshold vs 20 µs–10 ms poll interval, `retake()` 20 µs / 10 ms deferral, `stealWork` 4 passes + `runnext` on last pass). | ALREADY FIXED | Re-checked in rebuilt chapter against `$GOROOT/src/runtime/` (`stack.go:78`, `proc.go:3848-3875,6549-6557,6679,6743-6757`, `runtime2.go:143-146,804-820`) and `runtime/metrics/description.go`. | ALREADY FIXED |
| UnderTheHood (L1174): "All five are ordinary goroutines parked on runtime channels" + L1171 "`GOMAXPROCS updater (idle)` — periodically re-reads the CPU limit". | WRONG / IMPRECISE | Ran `GOTRACEBACK=system` on Go 1.27.4 and checked `$GOROOT/src/runtime/` (`proc.go:387,6638,7090-7146`, `mgcsweep.go:279`, `mgcscavenge.go:425`, `mfinal.go:210`): all five call `runtime.gopark`/`goparkunlock` on internal locks (none wait on Go channels), and `sysmon` checks the CPU limit at most once/sec and wakes `updateMaxProcsGoroutine` only when `GOMAXPROCS` needs resizing. | FIXED |
| Callout (L738): implied a goroutine in cgo stretches GC stop-the-world pauses and said assembly "isn't marked safe to interrupt". | WRONG / IMPRECISE | Checked `$GOROOT/src/runtime/cgocall.go:167` (`entersyscall()`) and `preempt.go:428-466` (`isAsyncSafePoint` skips all `abi.FuncFlagAsm` Go assembly functions). A cgo call enters `_Gsyscall` so `sysmon` can retake its P and GC STW does not wait on it (it only holds its OS thread); uninterruptible Go assembly stays `_Grunning` holding its P and *can* stretch STW pauses. | FIXED |
| Stop 2 Step 2 (L373): "The last M to go idle blocks in the netpoller (`epoll_wait`)". | IMPRECISE | Checked `$GOROOT/src/runtime/proc.go:3747-3811`: any M dropping its P when `sched.lastpoll.Swap(0) != 0` blocks in `netpoll(delay)` (no `npidle == gomaxprocs` requirement); other idle Ms sleep via `stopm()`. Reworded to "One idle M blocks in the netpoller (`epoll_wait` on Linux) while any others sleep". | FIXED |
| Hero latency table (L75) vs Stop 5 Step 3 table (L1105): `LOGIN_CAP=2` `/balance` p99 was `4.0 ms` in intro table vs `2.7 ms` in Step 3 table. | INCONSISTENT | Aligned L75 `4.0 ms` → `2.7 ms` to match the author's full-sweep Step 3 table row (L1105, matching how L74 quotes L1102). | FIXED |
| Intro (L64) & Stop 5 Step 1 (L782): "`ledger` Postgres database used in the last two chapters". | WRONG (cross-chapter ref) | Inspected `content/part-2/03-context-in-production.mdx` and `04-time-clocks-timers.mdx`: ch4 has no Postgres database, and ch3 names its 1M-account DB `checkout` (`accounts(id uuid, balance_cents bigint)`). Clarified schema and ch3 provenance while keeping `ledger` in commands. | FIXED |
| Stop 5 intro (L778): "32 logins each wanting a P for most of a second" contradicted L815 ("one hash takes about 66 ms of CPU"). | INCONSISTENT | Reworded to "32 clients sending logins back to back — each hash wanting a P for tens of milliseconds of pure CPU". | FIXED |
| Stop 5 Step 3 (L1115): "Throwing more goroutines at CPU-bound work never helps past the number of Ps. That's the practical version of Amdahl's law, below." | RULE WITHOUT REASON / IMPRECISE | Added reason (only `GOMAXPROCS` goroutines execute simultaneously; extras add queuing/preemption overhead) and separated queuing overhead from Amdahl's law (adding cores). | FIXED |
| Stop 5 Callout (L968): adding `if r.Context().Err() != nil { return }` after taking slot without noting `defer` placement. | CLARITY / SAFETY | Clarified "(and registering the `defer` that releases it, so the slot isn't leaked)". | FIXED |
| Typo `M's` (L375), arithmetic phrasing `7 -> 1003` (L522), missing Go version tags (`crypto/pbkdf2` Go 1.24, `/sched/latencies:seconds` Go 1.17, `/sched/goroutines/runnable:goroutines` Go 1.26), undefined jargon/acronyms (`I/O-bound`, `PBKDF2`, `p50`/`p99`, program counter/stack pointer, `cgroups`, CPU affinity mask, ring buffer, `read(2)`, `/proc/self/status`, `IOCP`, file descriptors, `cgo`, constant-time compare, histogram). | TYPO / JARGON / VERSIONS | Fixed all inline without altering chapter structure, H2 headings, frontmatter, or `<ChapterTabs>`. | FIXED |
| Go 1.27.4 runtime scheduler constants & behavior (`runq [256]`, `runnext`, `schedtick%61`, `stealTries = 4`, `runqgrab` `n = n - n/2`, `2*nmspinning < gomaxprocs-npidle`, `stackMin = 2048`, `startingStackSize` Go 1.19 adaptive, `forcePreemptNS = 10ms`, `sigPreempt = _SIGURG`, `forcegcperiod = 2m`, `maxmcount = 10000`, `_Psyscall_unused` Go 1.26, `cgroup_linux.go` floor of 2 / `ceil`, `schedtrace` format, `os.Pipe` netpoller registration, `NumGoroutine()` `gcount(false)` vs metric `gcount(true)`). | Verified | Directly inspected `$GOROOT/src/runtime/` (`runtime2.go`, `proc.go`, `stack.go`, `signal_unix.go`, `os_windows.go`, `preempt.go`, `cgroup_linux.go`, `cgocall.go`, `debug.go`, `metrics.go`, `metrics/description.go`) and `$GOROOT/src/os/pipe2_unix.go`, `file_unix.go`. | Verified |
| All 3 `<GoPlayground>` snippets (`sumSquares`, `NumGoroutine` vs metric, Amdahl), both `<CodeWalk>` step line ranges (all 10 steps exact), all 7 `ledgerapi/main.go` chunk line ranges, and `<Lab>` starter + fixed solution. | Verified | Executed all 3 `<GoPlayground>` snippets on Go 1.27.4 (outputs match: `total 3338615082255021824`, `1/6 -> 101/106 -> 1/6`, exact Amdahl table); ran `<Lab>` starter (fails 3 checks, no `ALL CHECKS PASS`) and fixed solution (`ALL CHECKS PASS`). | Verified |

## Prior report-only audit (Go 1.24.0, pre-rebuild)

Every falsifiable scheduler claim was checked against a fetched
primary source (Go runtime `proc.go` from the local Go 1.24.0 install, the official release
notes, and the `runtime/metrics` reference). Report-only; no edits applied.

## Findings (flagged claims)

| Claim (as written) | Verdict | Source | Proposed fix (NOT applied) |
|---|---|---|---|
| UnderTheHood: "A goroutine starts with a 2 KB stack (as of Go 1.4; **it was 4 KB before that**)." | **WRONG** | go.dev/doc/go1.4: "the default starting size for a goroutine's stack in 1.4 has been reduced **from 8192 bytes to 2048 bytes**." | Change "4 KB" → "8 KB". The pre-1.4 default was 8 KB (8192 B), not 4 KB. (The Recap line "starts at 2 KB" is correct and unaffected.) |
| Section header "**Scheduler metrics via runtime/metrics (Go 1.26)**" + code comment "`/sched/goroutines:goroutines` — current live goroutine count **(Go 1.26)**". | **WRONG (version attribution)** | pkg.go.dev/runtime/metrics confirms both metrics exist; go.dev/doc/go1.17: "a new metric tracking the distribution of goroutine scheduling latencies was also added" (`/sched/latencies:seconds`, 1.17). `/sched/goroutines:goroutines` dates to the package's introduction in Go 1.16. go.dev/doc/go1.26 only adds goroutine-*state* counts under `/sched/goroutines`, `/sched/threads:threads`, and `/sched/goroutines-created:goroutines`. | Don't attribute the two existing metrics to 1.26. `/sched/goroutines:goroutines` is since 1.16; `/sched/latencies:seconds` since 1.17. Reserve the "Go 1.26" tag for the genuinely new goroutine-state metrics, `/sched/threads:threads`, and `/sched/goroutines-created:goroutines`. |
| UnderTheHood: "work-stealing uses the **same algorithm introduced in Go 1.14**, with successive refinements to the idle-thread parking mechanism." | **WRONG (version attribution)** | Vyukov "Scalable Go Scheduler Design" + rakyll.org/scheduler: "Go has a work-stealing scheduler **since 1.1**, contributed by Dmitry Vyukov." Go 1.14 (go.dev/doc/go1.14) introduced **asynchronous preemption**, not work-stealing. | Change "introduced in Go 1.14" → "introduced in Go 1.1 (Vyukov's scalable scheduler)." Work-stealing and async preemption are distinct mechanisms from different releases. |
| ConceptCard (sysmon): "**Async preemption — Every ~10ms**, finds goroutines that have been running too long and sends SIGURG." | **IMPRECISE** | proc.go sysmon loop: poll interval starts at `delay = 20`µs and doubles "up to 10ms" (`if delay > 10*1000`); the *preemption threshold* is `const forcePreemptNS = 10 * 1000 * 1000 // 10ms`. | "Every ~10ms" conflates sysmon's polling cadence (20µs–10ms, adaptive) with the 10ms run-time threshold. Reword to "sends SIGURG to a goroutine that has held its P for more than ~10ms (`forcePreemptNS`)." The animation note already hedges this correctly, so this card is the only loose spot. |
| ConceptCard (sysmon): "Retake P from blocked syscall — If an M has been in a syscall for **more than 20µs**, sysmon retakes its P." | **IMPRECISE (true but conditional)** | proc.go `retake()`: comment "Retake P from syscall if it's there for **more than 1 sysmon tick (at least 20us)**" — BUT the code then has `if runqempty(pp) && nmspinning+npidle > 0 && pd.syscallwhen+10*1000*1000 > now { continue }`, i.e. if there's no other work and a spinning/idle P exists, retake is deferred up to 10ms. | The 20µs floor is right, but it's not an unconditional "retake at 20µs." Consider "at least ~20µs (one sysmon tick), but deferred up to ~10ms if there's no other work waiting." Optional tightening, not a hard error. |
| UnderTheHood (stealWork): "randomly scans up to `gomaxprocs` other Ps. When it finds a victim P with **more than one goroutine** in its queue, it locks the victim's `runqhead`/`runqtail`." | **IMPRECISE** | proc.go: `stealWork` runs `const stealTries = 4` passes over `stealOrder.start(cheaprand())`; it skips Ps flagged idle (`idlepMask`); `runqgrab` computes `n = n - n/2` (steal half, round up), which yields 0 for a single queued G unless `stealRunNextG` (only the last pass). So it effectively needs ≥2 queued Gs to steal a normal G — "more than one" is roughly right, but the "scans up to gomaxprocs Ps" understates the 4 retry passes, and on the final pass it will also try `runnext`. | Minor: note it makes up to 4 passes and that on the last pass it may also steal the victim's `runnext`. The "steal half" and pseudo-random victim claims elsewhere are CORRECT. |

## Silently-confirmed CORRECT claims (high-value, verified against source — not flagged)

- G/M/P model, M:N multiplexing, P as the G↔M intermediary — matches `runtime2.go` struct layout. ✓
- Local run queue is a ring buffer of **capacity 256** — `runq [256]guintptr` in `runtime2.go`. ✓
- `runnext` field bypasses the queue for a freshly-readied G — confirmed in `runtime2.go` comment + `runqgrab`. ✓
- Global-queue fairness check "**every `schedtick%61 == 0`**", 61 chosen to avoid rhythmic collisions — exact: `if pp.schedtick%61 == 0 && sched.runqsize > 0` with comment "Check the global runnable queue once in a while to ensure fairness." ✓
- Work-stealing **steals half** of a **pseudo-randomly chosen** victim's queue — `n = n - n/2` in `runqgrab`; victim order via `stealOrder.start(cheaprand())`. Comment: "Steal half of elements from local runnable queue of p2." ✓
- Idle P checks global queue + netpoller before stealing — confirmed (`schedule()` 61-check, `findRunnable`/`stealWork` ordering). ✓
- Async preemption added in **Go 1.14**, uses **SIGURG** on Unix; threshold ~10ms (`forcePreemptNS = 10*1000*1000`) — go.dev/doc/go1.14 ("Goroutines are now asynchronously preemptible… loops without function calls no longer… deadlock the scheduler"); `const sigPreempt = _SIGURG` in `signal_unix.go`. ✓
- SIGURG chosen because out-of-band data is "basically unused" — `signal_unix.go` comment confirms. ✓
- Windows uses `SuspendThread`/`ResumeThread` (no SIGURG) — confirmed in `os_windows.go`. ✓
- Async preemption can't interrupt cgo/un-annotated assembly — consistent with `preempt.go` async-safe-point logic + go1.14 platform caveats. ✓
- Netpoller uses epoll/kqueue/IOCP; **EPOLLET (edge-triggered)** on Linux — `netpoll_epoll.go`: `ev.Events = … | syscall.EPOLLET`. ✓
- Regular files don't use the netpoller (always "ready" to epoll) → blocking-syscall + P-handoff path — consistent with runtime netpoll design. ✓
- **GOMAXPROCS default changed in Go 1.25**: considers cgroup CPU bandwidth limit on Linux + periodic updates; disabled if set via env/`runtime.GOMAXPROCS`; `containermaxprocs`/`updatemaxprocs` GODEBUGs — go.dev/doc/go1.25 verbatim match. ✓
- **`runtime.SetDefaultGOMAXPROCS` (Go 1.25)** restores the runtime default "as if the GOMAXPROCS environment variable is not set" — go.dev/doc/go1.25 verbatim match. ✓
- `automaxprocs` now unnecessary for Go 1.25+, still correct for ≤1.24 — follows directly from the 1.25 release note. ✓
- Go 1.26 adds goroutine-state scheduler metrics under `/sched/goroutines` (the *new* additions) — go.dev/doc/go1.26 confirms (the version-tagging error above is only about the *pre-existing* two metrics). ✓
- Amdahl's law `1/((1-p)+p/n)`, ceiling `1/(1-p)`; 95% → 20×, 90% → 10× — arithmetic checks out (1/(1−0.95)=20). ✓
- Gustafson scaled speedup `n − (1−p)(n−1)` — standard form, correct. ✓
- Semaphore-via-buffered-channel pattern, GOMAXPROCS-sized; `select` for acquire+cancel; nil-map read note N/A here — code is correct and compiles. ✓

## Sources fetched

- https://go.dev/doc/go1.25 (GOMAXPROCS container-awareness, SetDefaultGOMAXPROCS)
- https://go.dev/doc/go1.14 (asynchronous preemption)
- https://go.dev/doc/go1.4 (goroutine stack size 8192→2048)
- https://go.dev/doc/go1.17 (scheduling-latency metric added)
- https://go.dev/doc/go1.26 (new scheduler metrics)
- https://go.dev/doc/go1.1 (scheduler — page copy abbreviated; corroborated below)
- https://go.dev/doc/go1.21 (no work-stealing change — negative confirmation)
- https://go.dev/doc/devel/release (release history)
- https://pkg.go.dev/runtime/metrics (/sched/latencies:seconds, /sched/goroutines:goroutines descriptions + existence)
- Local primary source: /usr/local/go/src/runtime/proc.go, runtime2.go, signal_unix.go, os_windows.go, preempt.go, netpoll_epoll.go (Go 1.24.0) — exact constants: `runq [256]`, `schedtick%61`, `forcePreemptNS = 10ms`, `n = n - n/2`, `sigPreempt = _SIGURG`, sysmon delay 20µs→10ms, `EPOLLET`, retake() 20µs/10ms thresholds.
- Corroborating secondary (Vyukov scheduler design): https://rakyll.org/scheduler/ ("work-stealing scheduler since 1.1, contributed by Dmitry Vyukov")

## Tally

CORRECT: ~22 (load-bearing claims verified, listed above) · IMPRECISE: 3 · OUTDATED: 0 · WRONG: 3 · UNVERIFIABLE: 0
