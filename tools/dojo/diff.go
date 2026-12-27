package main

import (
	"fmt"
	"strings"
)

// FileStat tracks added and deleted line counts for git-diff-stat display.
type FileStat struct {
	Path      string
	Added     int
	Deleted   int
	Removed   bool
	Unchanged bool
}

// computeLineStats counts added and deleted lines between before and after using LCS.
func computeLineStats(before, after string) (added, deleted int) {
	a := splitLines(before)
	b := splitLines(after)
	ops := diffOps(a, b)
	for _, op := range ops {
		switch op.kind {
		case '+':
			added++
		case '-':
			deleted++
		}
	}
	return added, deleted
}

type diffOp struct {
	kind byte // ' ', '-', '+'
	text string
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// diffOps computes an exact LCS line diff between slices a and b.
func diffOps(a, b []string) []diffOp {
	n, m := len(a), len(b)
	// Strip common prefix and suffix to keep DP tiny on large files.
	prefix := 0
	for prefix < n && prefix < m && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < n-prefix && suffix < m-prefix && a[n-1-suffix] == b[m-1-suffix] {
		suffix++
	}

	am := a[prefix : n-suffix]
	bm := b[prefix : m-suffix]
	nm, mm := len(am), len(bm)

	var ops []diffOp
	for i := 0; i < prefix; i++ {
		ops = append(ops, diffOp{kind: ' ', text: a[i]})
	}

	// Build LCS table on middle slice.
	dp := make([][]int, nm+1)
	for i := range dp {
		dp[i] = make([]int, mm+1)
	}
	for i := nm - 1; i >= 0; i-- {
		for j := mm - 1; j >= 0; j-- {
			if am[i] == bm[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	i, j := 0, 0
	for i < nm && j < mm {
		if am[i] == bm[j] {
			ops = append(ops, diffOp{kind: ' ', text: am[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, diffOp{kind: '-', text: am[i]})
			i++
		} else {
			ops = append(ops, diffOp{kind: '+', text: bm[j]})
			j++
		}
	}
	for ; i < nm; i++ {
		ops = append(ops, diffOp{kind: '-', text: am[i]})
	}
	for ; j < mm; j++ {
		ops = append(ops, diffOp{kind: '+', text: bm[j]})
	}
	for k := n - suffix; k < n; k++ {
		ops = append(ops, diffOp{kind: ' ', text: a[k]})
	}
	return ops
}

// unifiedDiff returns readable context-hunk diff lines ("-...", "+...", " ...").
func unifiedDiff(got, want string) []string {
	ops := diffOps(splitLines(got), splitLines(want))
	changed := make([]bool, len(ops))
	anyChange := false
	for i, op := range ops {
		if op.kind != ' ' {
			anyChange = true
			for k := max(0, i-3); k <= min(len(ops)-1, i+3); k++ {
				changed[k] = true
			}
		}
	}
	if !anyChange {
		return nil
	}
	var out []string
	skipping := false
	for i, op := range ops {
		if !changed[i] {
			if !skipping && len(out) > 0 {
				out = append(out, "  ...")
				skipping = true
			}
			continue
		}
		skipping = false
		switch op.kind {
		case '-':
			out = append(out, "- "+op.text)
		case '+':
			out = append(out, "+ "+op.text)
		default:
			out = append(out, "  "+op.text)
		}
	}
	return out
}

// formatDiffStat renders a tdl-style colored git diff --stat block.
func formatDiffStat(stats []FileStat, p palette) string {
	var shown []FileStat
	maxPath := 0
	maxTotal := 0
	totalAdd, totalDel := 0, 0
	for _, st := range stats {
		if st.Unchanged {
			continue
		}
		shown = append(shown, st)
		if len(st.Path) > maxPath {
			maxPath = len(st.Path)
		}
		tot := st.Added + st.Deleted
		if tot > maxTotal {
			maxTotal = tot
		}
		totalAdd += st.Added
		totalDel += st.Deleted
	}
	if len(shown) == 0 {
		return ""
	}

	const maxBar = 28
	var b strings.Builder
	for _, st := range shown {
		tot := st.Added + st.Deleted
		plusN, minusN := st.Added, st.Deleted
		if maxTotal > maxBar && tot > 0 {
			scaled := max(1, tot*maxBar/maxTotal)
			plusN = st.Added * scaled / tot
			minusN = scaled - plusN
			if st.Added > 0 && plusN == 0 {
				plusN = 1
				if minusN > 0 {
					minusN--
				}
			}
			if st.Deleted > 0 && minusN == 0 {
				minusN = 1
				if plusN > 0 {
					plusN--
				}
			}
		}
		bar := p.green(strings.Repeat("+", plusN)) + p.red(strings.Repeat("-", minusN))
		fmt.Fprintf(&b, " %-*s | %3d %s\n", maxPath, st.Path, tot, bar)
	}

	noun := "files"
	if len(shown) == 1 {
		noun = "file"
	}
	var parts []string
	parts = append(parts, fmt.Sprintf("%d %s changed", len(shown), noun))
	if totalAdd > 0 {
		parts = append(parts, fmt.Sprintf("%d insertion(s)(+)", totalAdd))
	}
	if totalDel > 0 {
		parts = append(parts, fmt.Sprintf("%d deletion(s)(-)", totalDel))
	}
	fmt.Fprintf(&b, " %s\n", p.dim(strings.Join(parts, ", ")))
	return b.String()
}
