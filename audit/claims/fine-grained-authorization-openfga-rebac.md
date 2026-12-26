# Claims Audit — `appendix/44-fine-grained-authorization-openfga-rebac`

## Proofread pass (2026-12-26)
- **Google Zanzibar & OpenFGA model:** verified Zanzibar 2019 USENIX ATC claims (trillions of tuples, millions of checks/sec, <10ms p95, Zookies, Leopard index), OpenFGA 1.1 DSL syntax (`model / schema 1.1`, direct `[type]`, computed userset `or`/`and`/`but not`, tuple-to-userset `relation from tupleset`), and OpenFGA Go SDK `fgaClient.Check(ctx).Body(client.ClientCheckRequest{...}).Execute()` shape.
- **Internal consistency & schema alignment:**
  - Fixed `<SpacedRecall>` chapter number (`SQL Databases & Repositories` `part 2, ch01` → `part 1, ch18` per `content/part-1/18-sql-databases.mdx`).
  - Aligned Stop 2 GoPlayground `evidenceType` AST (`can_view`) with the OpenFGA schema on line 430 (`define can_view: uploader or can_assess from control` — `Union` referencing `"uploader"`, instead of unused `Union` + mismatched `Direct`).
  - Harmonized `org:` vs `organization:` tuple prefixes in `<Scene>` (line 209) and `<ExecTimeline>` (line 599), and updated `<ExecTimeline>` Step 3 (line 597) to reference the actual `wire_transfer` `can_execute` rule.
- **CodeWalk, Concurrency, & Exercises:**
  - Fixed Stop 3 `<CodeWalk>` Steps 2 & 3 line ranges (`62-87`/`88-96` → `62-85`/`87-101`).
  - Fixed Stop 4 `SingleflightGroup.Do` to remove `g.m[key]` before `c.wg.Done()` inside `defer` (prevents stale completed entries and panic deadlocks), and added a production warning comment on `X-User-ID`.
  - Updated Exercise 4 `ConcurrentEvaluator` to actually include a thread-safe `visited`/cycle-detection guard and a third cyclic branch in `main()` matching the prompt and comment.
  - Fixed Go string literal quoting in `<Lab>` Hint 1 (`'%s#%s@%s'` → `"%s#%s@%s"`), and expanded `SOC 2/SOX`, `DSL`, `MFA`, `AST`, `ACL`, and `DFS`.
- **Lab & Snippets:** verified Lab starter (fails Checks 2 & 4), Lab solution under `-race` (`ALL CHECKS PASS`), `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
