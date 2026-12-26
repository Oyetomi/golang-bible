# Fact check — dsa-backtracking

Chapter: `content/appendix/09-dsa-backtracking.mdx`
Date: 2026-12-26

| Claim / check | Verdict | Source / Verification | Action |
|---|---|---|---|
| Stop 4 `<ExecTimeline>` 4-Queens step 2 (`Column 1 and 3 conflict`) | Wrong | With a queen at `(0,0)`, row 1 columns `0` (column) and `1` (diagonal) conflict; columns `2` and `3` are both free. | Fixed to "Columns 0 and 1 conflict (same column and diagonal). Column 2 is the first free column — place queen." |
| Stop 2 `<Gotcha>` used Python `and` (`if i > start and nums[i] == nums[i-1]`) | Syntax bug | Go logical AND is `&&`. | Fixed to `&&`. |
| Stop 4 `<Gotcha>` said Word Search OR chain short-circuits "after restoring `board[r][c] = tmp`" | Backwards order | `found := bt(...) || ...` executes before `board[r][c] = tmp`. | Fixed ordering in explanation. |
| Stop 4 Word Search time complexity `O(m * n * 4^L)` | Loose bound | After the first step (4 directions), the previous cell is marked `#`, leaving at most 3 directions (`O(m * n * 3^L)`, commonly upper-bounded as `O(m * n * 4^L)`). | Tightened to `O(m * n * 3^L)` while noting the common `O(m * n * 4^L)` bound. |
| Unexplained abbreviations `POS`, `TLE`, `PnL`, `AC` | Unexplained jargon | First occurrence in chapter. | Expanded `point-of-sale (POS)`, `timeouts (TLE, Time Limit Exceeded)`, `profit-and-loss (PnL)`, and `AC (Accepted)`. |
| All 3 `<CodeWalk>` line ranges & prose line refs (`subsets`, `permute`, `solveNQueens`) | Verified | Counted every line in all 3 code blocks; all step ranges match exactly. | None needed. |
| N-Queens solution counts (`N=4 -> 2`, `N=8 -> 92`, `N=9 -> 352`), count-pruning bound `n-(k-len(path))+1`, Exercise 2 complexity `O(n * 2^n)` | Verified | Checked algebraically and against OEIS A000170. | None needed. |
| `<Lab>` starter & solution | Verified | Tested on Go 1.27.4: starter fails count/membership checks; solution prints `ALL CHECKS PASS`. | Verified. |
