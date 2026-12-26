# Accuracy audit — redis-store

Chapter: `content/track-redis/02-redis-store.mdx`
Mode: Proofread pass applied (2026-12-26).

## Proofread pass updates (2026-12-26)

| Claim / item checked | Verdict | Source / verification (Go 1.27.4) | Status |
|---|---|---|---|
| `ProjectMap` marked `go.mod` as `status: "new"` even though Lesson 1 created it (`01-redis-intro.mdx:264`) and Lesson 3 omits `status: "new"` (`03-redis-tests-first.mdx:33`). | **INCONSISTENT** | Cross-checked `01-redis-intro.mdx:264` and `03-redis-tests-first.mdx:33`. Dropped `status: "new"` from `go.mod` in `ProjectMap`. | FIXED |
| `RelationAnim` Frame 4 said `"every caller and every method shares the one real store"` (and Frame 2 `"without a make"`). | **IMPRECISE / AWKWARD** | Each `kv.New()` allocates a distinct `Store`; updated Frame 4 to `"the caller and every method called on it share that one real store"` and Frame 2 to `"without make"`. | FIXED |
| `<CodeWalk>` #1 (`kv/store.go · lines 1–12`) Step 2 (`lines: "5-7"`) said `"This line only declares the field"`; Step 3 (`lines: "10-11"`) omitted closing `}` on line 12. | **OFF-BY-ONE / MISMATCH** | Line-counted fenced block (lines 1–12). Updated Step 2 note to `"Line 6 only declares the field"` and Step 3 `lines` to `"10-12"`. | FIXED |
| `<CodeWalk>` #2 (`kv/store.go · Set, Get, Del, Len`) omitted closing `}` in Steps 2–4 (`"7-9"`, `"13-16"`, `"20-21"`) and caption said `"Three commands"` for a 4-method block (`Set`, `Get`, `Del`, `Len`). | **OFF-BY-ONE / MISMATCH** | Line-counted fenced block (lines 1–22). Updated ranges to `"7-10"`, `"13-17"`, `"20-22"` and caption to `"Four methods, one shape: ..."`. | FIXED |
| `"The rule most Go code follows: if any method needs a pointer receiver, give them all one."` stated without its reason. | **RULE WITHOUT REASON** | Added 1-sentence rationale (even read-only methods like `Get`/`Len` will later lock a `sync.Mutex`, where a value receiver would copy the lock and break mutual exclusion; keeping all methods on `*Store` preserves one consistent method set). Verified `go vet` `copylocks` diagnostic (`passes lock by value: ... contains sync.Mutex`) on Go 1.27.4. | FIXED |
| Stop 3 Step 2 claimed `"A map variable that was never created with make is nil"` (omitting map literals) and only mentioned reads being safe on a nil map. | **IMPRECISE** | Verified Go spec + `$GOROOT/src/internal/runtime/maps/map.go:669` (`Delete` returns early when `m == nil`). Clarified `make` or a map literal (`map[string]string{}`), and noted `len` (0) and `delete` (no-op) are also safe on a nil map. | FIXED |
| `slices.Sort` cited without Go version attribution (1.21+ feature per `_REBUILD_STANDARD.md`). | **MISSING VERSION** | `go doc slices.Sort` (`slices` package added in Go 1.21). Added `(added in Go 1.21)`. | FIXED |
| Undefined terms / syntax on first use: `struct`, exported/unexported capitalization (`Store`/`New` vs `data`), blank identifier `_`, `zero value`, `defer`/`recover()`, `constant-time` (used in Recap), variadic `...string`. | **CLARITY** | Added concise inline plain-English glosses on first use without reordering sections. | FIXED |
| `kv/store.go` + `kv/cmd/demo/main.go` runnable behavior, `go vet`, `go doc .`, and measured output (`GET`/`DEL`/`keys stored: 1`/`zero-value Store: assignment to entry in nil map`). | **CORRECT** | Ran `nice -n 15 env GOMAXPROCS=2 go run ./cmd/demo`, `go vet ./...`, and `go doc .` in temp module (`go 1.27`) on Go 1.27.4; stdout matched printed ```text block byte-for-byte. Verified panic string in `$GOROOT/src/runtime/map.go:21`. | Verified |
| `<CodeWalk>` #3 (`kv/cmd/demo/main.go`) all 5 `lines` ranges (`10-11`, `12-14`, `16-21`, `23-24`, `26-28`) and inline line references (`16`, `18`, `20`, `27`). | **CORRECT** | Line-counted fenced block (29 lines); every range and prose line reference matches exact code lines. | Verified |
| Pointer size `*Store` = 8 bytes on 64-bit; Exercise 3 value-receiver `Set` keeps `writes == 0` while updating shared map. | **CORRECT** | Executed Exercise 3 repro on Go 1.27.4 (`arm64`): `writes=0, a="1" (true), ptrSize=8`. | Verified |
| Go map internals: Swiss Table design since Go 1.24, parallel per-slot 7-bit hash fingerprints (`H2`), randomized iteration order since Go 1, map never shrinks after deleting keys. | **CORRECT** | Verified directly in Go 1.27.4 `$GOROOT/src/internal/runtime/maps/map.go:18-62,668-781` (8-slot groups, 8-byte `ctrlGroup`, `matchH2`, no shrinking in `Delete`/`Clear`), `$GOROOT/src/internal/runtime/maps/table.go:757-758` (`it.entryOffset = rand(); it.dirOffset = rand()`), Go 1 release notes (`go.dev/doc/go1`), and Go 1.24 release notes (`go.dev/doc/go1.24`). | Verified |
| Redis command semantics: `DEL` returns 1 then 0; `GET` returns `nil` for missing key; `EXISTS a a` returns 2 if `a` exists; `RENAME` returns `ERR no such key` when `from` is missing and succeeds as a no-op when `from == to` (Redis 3.2+). | **CORRECT** | Verified against Redis command documentation (`redis.io/docs/latest/commands/exists/`, `redis.io/docs/latest/commands/rename/`, `redis.io/docs/latest/commands/del/`). | Verified |
| `<Lab>` ("A Store That Answers Honestly") starter fails and fixed solution passes; Scoreboard items/points match chapter components. | **CORRECT** | Ran Lab starter on Go 1.27.4: 4 `FAIL` lines (`panic: assignment to entry in nil map`), no `ALL CHECKS PASS`. Ran fixed solution on Go 1.27.4: prints `ALL CHECKS PASS`. Verified Scoreboard 3 QuickChecks + 3 Exercises + 60-pt Lab match chapter. | Verified |

## Sources checked
- `$GOROOT/src/runtime/map.go:21` (`assignment to entry in nil map`)
- `$GOROOT/src/internal/runtime/maps/map.go:18-62,668-792` (Swiss Table groups, 7-bit `H2` fingerprints, `Delete`/`Clear` no-shrink)
- `$GOROOT/src/internal/runtime/maps/group.go:115-160` (`ctrl` / `ctrlGroup` / `matchH2`)
- `$GOROOT/src/internal/runtime/maps/table.go:478-550,741-763` (`table.Delete`, `Iter.Init` `rand()` offsets)
- `go doc slices.Sort` (Go 1.27.4)
- https://go.dev/doc/go1 (Go 1 randomized map iteration order)
- https://go.dev/doc/go1.24 (Go 1.24 Swiss Table map implementation)
- https://redis.io/docs/latest/commands/exists/ (repeated key counted per occurrence)
- https://redis.io/docs/latest/commands/rename/ (`ERR no such key`; same-key rename succeeds since Redis 3.2.0)
