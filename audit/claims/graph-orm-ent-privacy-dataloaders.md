# Claims Audit — `appendix/45-graph-orm-ent-privacy-dataloaders`

## Proofread pass (2026-12-26)
- **`entgo.io/ent/privacy` API verified against `github.com/ent/ent/master/privacy/privacy.go`:** confirmed `Skip`, `Allowf`, `Denyf`, `AlwaysAllowRule()`, `AlwaysDenyRule()`, `Policy`, and default-Allow (`nil`) when all rules return `Skip` (requiring trailing `privacy.AlwaysDenyRule()` to fail closed).
- **Fixed self-import & package-name collision in Stop 2 `TraverseTenant` snippet (lines 616–643):** moved out of generated `package intercept` into `package tenantintercept` (`internal/intercept/tenant.go`), aliased `entgo "entgo.io/ent"` alongside `"meridian/ent"` so `*ent.AccountQuery` resolves cleanly without a self-import cycle.
- **SQL operator-precedence tenant-isolation fix (Exercise 2):** wrapped caller conditions in parentheses (`WHERE tenant_id = $1 AND (...)`) so an `OR` clause inside caller filters cannot bypass `tenant_id` scoping.
- **Internal consistency & formatting:**
  - Fixed `<SpacedRecall>` chapter numbers (`part 2, ch08` → `part 1, ch18` for `SQL & Databases in Go`; `part 1, ch04` → `part 1, ch07` for `The context Package, In Depth`).
  - Fixed Stop 1 GoPlayground comment `$100` → `$1,000` (matching `100_000` cents on line 493).
  - Quoted Mermaid node & edge labels containing parentheses/slashes/`=` (lines 534–541).
  - Replaced raw LaTeX `$N$` with plain `N` (line 947), stripped literal backticks and fixed Go string quotes in plain-text `<Lab>` `hints` props, verified Stop 4 `<CodeWalk>` ranges (`24-43`, `46-71`, `73-111`, `143-168`), and expanded `SDL`, `O2M`, `M2O`, and `SaaS`.
- **Lab & Snippets:** verified Lab starter (fails deduplication & cross-tenant isolation), Lab solution under `-race` (`ALL CHECKS PASS`), `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
