# Claims Audit — `appendix/42-wasm-wasi-plugin-architecture`

## Proofread pass (2026-12-26)
- **Go 1.24+ WASI reactor build (`GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared` + `//go:wasmexport`):** compiled Stop 2's `guest/fee_plugin.go` directly on `go1.27.4` (`rc=0`, 1.91 MB `.wasm`). Updated line 234 (`-target=wasip1`) and line 250 (noting modern TinyGo also supports `//go:wasmexport`).
- **Wazero JIT W^X memory protection (line 548):** corrected `PROT_READ | PROT_WRITE | PROT_EXEC` simultaneous RWX mapping description to W^X (`PROT_READ | PROT_WRITE` during code emission, then permission flip to `PROT_READ | PROT_EXEC` before execution).
- **ISO 4217 numeric codes (Exercise 3):** verified `978 = EUR`, `826 = GBP`, `392 = JPY`. Verified Stop 5 fee calculation (`250000 * 29 / 1000 = 7250`).
- **CodeWalk, Exercises, Lab, & Jargon:** fixed Stop 4 `<CodeWalk>` Step 5 range (`78-100` → `78-101`), corrected Exercise 1's `slice capacity` → `slice length` and added zero-copy aliasing caveat, added `(0,0)` and `(0xFFFFFFFF,0)` edge-case checks in Exercise 2 to match its prompt, removed dead `errChan` in Exercise 4, stripped literal backticks from plain-text `<Lab>` `hints` props, and expanded `ISO 8583`, `ABI`, `POSIX`, `stdio`, `FX`, and `SSA`. Verified `<SpacedRecall>` chapter numbers against `content/_manifest.json`.
- **Lab & Snippets:** verified Lab starter (fails UnpackABI + panics on OOB read), Lab solution (`ALL CHECKS PASS`), `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
