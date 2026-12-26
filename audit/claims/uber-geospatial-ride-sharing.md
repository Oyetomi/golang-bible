# Claims Audit — `appendix/47-uber-geospatial-ride-sharing`

## Proofread pass (2026-12-26)
- **Uber H3 v4 geometry & bit layout:**
  - Verified H3 64-bit integer bit layout (bit 63 reserved, 62..59 mode, 58..56 reserved, 55..52 resolution, 51..45 base cell, 44..0 fifteen 3-bit child digits) against the `h3-go` v4.5.0 sample hex cells (`08828308281fffff` = mode 1 res 8, `08029fffffffffff` = mode 1 res 0).
  - Aligned `<Define term="H3 Index">` Resolution 0 area (`4.1 million km²` → `4.36 million km²`) to match H3 v4's `4,357,449 km²` table value on line 439.
- **Invalid Go syntax in `<Lab>` Hint 3 (line 1101):** replaced non-compiling map-field assignment `d.drivers[id].Available = false` with copy-modify-writeback (`drv := d.drivers[id]; drv.Available = false; d.drivers[id] = drv`).
- **Exercises & CodeWalk:**
  - Fixed Exercise 1 prompt (`flat math` → `spherical Haversine formula`) to match its title and code, and clamped `a <= 1` before `math.Sqrt(1-a)` to prevent `NaN` on antipodal points.
  - Added `RunBatchTicker` (`time.NewTicker`) to Exercise 3 so the solution implements the 200ms ticker batcher asked for in its prompt.
  - Verified Stop 6 `<CodeWalk>` line ranges (`10-33`, `55-70`, `72-116`, `118-135`) and `<SpacedRecall>` chapter refs (`appendix/30`, `part-3/04`).
- **Formatting & Jargon:** replaced raw LaTeX (`$O(\log N)$`, `$O(1)$`, `$O(N)$`, `$R$`, `$k$-ring`), stripped literal backticks from plain-text `<QuickCheck>` prop (line 297), and expanded `WAL`, `CRUD`, `ETA`, and `APNs`/`FCM`.
- **Lab & Snippets:** verified Lab starter (fails test 1 with `not implemented`), Lab solution (`ALL CHECKS PASS`), Exercise 3 ticker execution, `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
