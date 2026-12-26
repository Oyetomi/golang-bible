# Claims Audit: `appendix/16-mistakes-functions-methods-errors.mdx` (`mistakes-functions-methods-errors`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **`errors.AsType[E error]` (Go 1.26+)**: Verified in `$GOROOT/api/go1.26.txt:129` (`pkg errors, func AsType[$0 error](error) ($0, bool)`).
- **Typed-nil `error` interface behavior**: Verified on `go1.27.4` — `validateBad(33, "John")` returns non-nil interface holding `(*main.MultiError)(nil)`.
- **All 6 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for `Account.Deposit`, `atBad`/`atGood`, `MultiError`, `record` defer, `TransientError`, and `writeBad`/`writeGood` — all exact.
- **Error wrapping / multi-error timeline**: Go 1.13 (`%w`, `errors.Is`, `errors.As`, `Unwrap() error`), Go 1.20 (`errors.Join`, multiple `%w`, `Unwrap() []error`), Go 1.26 (`errors.AsType[T]`) — verified accurate.

### Fixes applied
1. **Stop 1 `<ConceptCard>` & Exercise 1 (`Wallet`)**: Changed "embeds a `sync.Mutex`" to "contains a `sync.Mutex`" (in Exercise 1 `Mu sync.Mutex` is a named field, not embedded, and Chapter 13 warns against embedding `sync.Mutex`).
2. **Stop 3 `<GoPlayground>` #3 (`validateBad`)**: Printed `%T(%v)` so stdout displays `*main.MultiError(<nil>)` rather than printing `<nil>` after `err != nil`, preserving exact line numbers.
3. **Exercise 3 (`sumAmounts`)**: Added missing `if err != nil { return 0, err }` error check in the edge-caller comment before `defer f.Close()`.
4. **Exercise 5 (`export`)**: Aligned prompt signature to `export(w io.WriteCloser, data []byte) error` to match the solution.
