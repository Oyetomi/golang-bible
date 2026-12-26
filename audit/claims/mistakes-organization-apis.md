# Claims Audit: `appendix/13-mistakes-organization-apis.mdx` (`mistakes-organization-apis`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go 1.27 `go vet` / `go test` analyzers** (Stop 6 `<UnderTheHood>`): Verified against `$GOROOT/src/cmd/vet/doc.go` and `$GOROOT/src/cmd/go/internal/test/test.go` on `go1.27.4`. `hostport`, `waitgroup`, and `stdversion` are all registered `go vet` analyzers, and `-stdversion` is enabled in `defaultVetFlags` run automatically by `go test`.
- **Variable shadowing & short variable declaration** (`:=` vs `=`): Verified against Go language specification (short variable declarations only reuse variables declared in the *same* block; outer-scope names are shadowed).
- **Package load order** (Stop 2 `<ExecTimeline>`): Package-level variables initialize in dependency order, followed by `init()` functions in lexical filename order passed to the compiler by `go build`, before `main()`.
- **CodeWalk line ranges**: Counted exact 1-indexed lines for both `<CodeWalk>` blocks (`buildClient` updated final step `21-25` -> `21-26`; `newServer` `10-13`, `15`, `17-18`, `20-26`, `28-31` all exact).

### Fixes applied
1. **Lab `objective` & prose (`nil` vs `""`)**: `connect(withTLS bool) (string, error)` returns a `string` whose zero value is `""` (empty string), not `nil`. Fixed `objective` ("returns an empty string (\"\")") and body ("watch the empty result vanish") to match the starter code and verifier.
2. **Stop 4 `<QuickCheck>` explain (`max` vs `slices.Max`)**: Builtin `max` takes variadic arguments (`max(a, b, ...)`), not a slice; clarified Go 1.21+ ships `slices.Max` for slices alongside builtin `max` for individual arguments.
3. **Stop 5 `<ConceptCard label="Embed deliberately">`**: Replaced inaccurate "*is-a* composition" wording with accurate Go method-forwarding semantics (embedding promotes methods/fields, not OOP subtyping).
4. **Stop 6 `<UnderTheHood>` (`golangci-lint` shadow config)**: `shadow` is an analyzer inside `govet` rather than a standalone `golangci-lint` linter; clarified `govet` with `shadow` enabled plus `predeclared` for built-in names.
5. **Clarity & jargon**: Glossed "nominal languages" in Stop 3 `<Define>` and expanded `continuous integration (CI)` on first use in HeroCard.
