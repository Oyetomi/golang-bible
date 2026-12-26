# Claims Audit: `appendix/15-mistakes-control-flow-strings.mdx` (`mistakes-control-flow-strings`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Stdlib version history** (Stop 6 `<UnderTheHood>`): Verified against `$GOROOT/api/` — `strings.Builder` added in Go 1.10 (`go1.10.txt:604`), `strings.Clone` added in Go 1.18 (`go1.18.txt:180`), per-iteration `for` loop variables and integer `range n` added in Go 1.22.
- **Substring backing-array sharing vs `strings.Clone` / `string([]byte(...))`**: Verified on `go1.27.4` with `unsafe.StringData` (`log[:36]` shares backing pointer; both `strings.Clone` and `string([]byte(...))` allocate new backing bytes).
- **UTF-8 byte lengths & offsets**: `"café"` indices `0 1 2 3`, `"₦汉"` 6 bytes / 2 runes (`s[0] == 0xe2`), `"a₦c"` byte offsets `0, 1, 4` — verified accurate.
- **All 7 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for every block (`accounts`, `arr`/`s`, `break loop`, `"₦汉"`, `"a₦c"`, `TrimRight`/`TrimSuffix`, `strings.Clone`) — all line ranges match.

### Fixes applied
1. **Stop 3 `<CodeWalk>` #3 step 3 (wrong label identifier)**: Note said `scan:` / `break scan` while the actual Go code uses `loop:` / `break loop`. Aligned note to `loop:` / `break loop`.
2. **Closing `<Narrator>` (semantic inversion)**: Fixed `"A range value is a copy you write through"` -> `"A range value is a copy you can't write through"` (matching the entire chapter's lesson).
3. **`<Lab>` Hint 3 (signature mismatch with read-only `main`)**: Clarified that changing `applyFee` to `[]*Account` is an alternative design in real code, while this lab's read-only `main` passes `[]Account` so learners should use the index loop.
4. **Stop 2 `<GoPlayground>` #2**: Replaced `_ = v` with `fmt.Print(v, " ")` (keeping exact line count) so the loop actually displays `0 1 99`, matching `<CodeWalk>` step 5 ("The loop sees 99").
5. **Stop 4 `<ConceptCard>` & Stop 5 `<CodeWalk>` #6 & Stop 3 `<BeforeAfter>`**: Updated label `for i := range s` -> `for i, r := range s` to match body prose referencing the rune value; updated `TrimSuffix` note to include leading space `" Inc"`; expanded `fd` to `file-descriptor (fd)`.
