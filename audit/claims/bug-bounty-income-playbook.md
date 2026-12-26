# Claims Audit: `appendix/36-bug-bounty-income-playbook.mdx` (`bug-bounty-income-playbook`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **FIRST CVSS v3.1 Base Score & Roundup formula (Exercise 4)**: Verified mathematically and on `go1.27.4` — `S:U` (`AV=0.85, AC=0.77, PR=0.62, UI=0.85, C=0.56`) computes `6.4302...` → Roundup `6.5` Medium; `S:C` (`PR=0.68`, `1.08` multiplier, `7.52*(ISS-0.029) - 3.25*(ISS-0.02)^15`) computes `7.67035...` → Roundup `7.7` High.
- **Stop 2 `<CodeWalk>` line ranges**: Verified `6-9`, `16-17`, `18-19`, `31-34`, `36-38` against exact 1-indexed Go lines.

### Fixes applied
1. **The Lab intro contradiction (`appendix/36:679`)**: Fixed intro prose that contradicted the starter code on both bugs (claimed `401` was classified as a bypass and benign timestamp-length diffs were falsely flagged; actual starter lets `401`/`403` fall through to `DIFF_CONTENT` and flags any pair of `200`s as `BYPASS` regardless of length difference).
2. **Raw LaTeX cleanup (`appendix/36:466-475`)**: Replaced `$\to$`, `$> 95\%$`, `$\pm 2\%$`, `$S:C$`, and `$S:U$` in `<UnderTheHood>` with plain Unicode/text.
3. **Exercise 1 division-by-zero guard (`appendix/36:501`)**: Guarded `ownerLen > 0` before dividing `diff/float64(ownerLen)`.
4. **Glosses**: Expanded `ORM`, `OAST`, `US DoD`, `AV/AC/PR/UI`, `ISS`, and `PoC`.
