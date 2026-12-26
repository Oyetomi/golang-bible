# Fact check — dsa-graphs

Chapter: `content/appendix/07-dsa-graphs.mdx`
Date: 2026-12-26

| Claim / check | Verdict | Source / Verification | Action |
|---|---|---|---|
| `[][]int` called "dense graphs, nodes numbered 0…N-1" (line 157) | Imprecise | `[][]int` is an adjacency list (still O(V+E), suited for sparse graphs too); it assumes *contiguous/dense node IDs* `0…N-1`, not dense edges. | Clarified to "contiguous node IDs numbered 0…N-1". |
| Unexplained abbreviations `TLE`, `OOM` (line 167) and `MST` (line 759) | Unexplained jargon | First occurrence in chapter. | Expanded `TLE (Time Limit Exceeded)`, `OOM (run out of memory)`, and `minimum spanning tree (MST)`. |
| `container/heap` still has no generic `heap.New[T]` in Go 1.27 | Verified | `go doc container/heap` on `go1.27.4` lists only `Fix`, `Init`, `Pop`, `Push`, `Remove`, `Interface`. | Kept as written. |
| Stop 2 & Stop 5 `<CodeWalk>` line ranges and line 1007 callouts (`37`, `48`, `52`) | Verified | Counted every line in both code blocks; all ranges and individual line refs match exactly. | None needed. |
| `trace:unionfind` Frame 5 `union(4,3)` path compression of node 3 | Verified | `find(3)` compresses `3 -> 2 -> 0` to `parent[3]=0`, then rank[0]=2 > rank[4]=1 sets `parent[4]=0`. | None needed. |
| DSU complexity O(α(n)), α(n) ≤ 4 for n ≤ 10^80 | Verified | Tarjan (1975); inverse Ackermann ≤ 4 up to 2^(2^(2^(2^16))). | None needed. |
| Exercise 4 `findCheapestPrice` labeled edge count as `stops` and omitted stale-entry guard | Imprecise / missing optimization | `cur.stops` counts flights/edges (0 at `src`, up to `k+1` for `k` stops); without `cur.cost > dist[cur.node][cur.flights]`, stale entries re-relax edges. | Renamed field to `flights`, clarified `k` stops = `k+1` flights, added stale-entry skip. |
| Exercise 5 `ladderLength` complexity stated as `O(N·L·26)` | Wrong | `string(bs)` allocation + map hashing costs `O(L)` per candidate ⇒ `O(N·L²·26)`; assumes lowercase ASCII `'a'..'z'`. | Corrected to `O(N·L²·26)` and noted lowercase ASCII scope. |
| `<Lab>` verifier count ("9 concrete checks" / "every check fails") | Inaccurate count | `main()` contains 8 checks; stubs return `-1`/`nil` so 5 fail and 3 negative checks pass. | Updated to 8 checks and accurate description. |
| `<Lab>` starter & solution | Verified | Tested on Go 1.27.4: starter fails 5 checks; solution prints `ALL CHECKS PASS`. | Verified. |
