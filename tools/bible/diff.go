package main

import "strings"

// diffLines compares two files line by line using the longest common
// subsequence. Lines only in a start with "-", lines only in b with "+".
// Long unchanged stretches are cut down to a little context.
func diffLines(a, b string) []string {
	x, y := splitLines(a), splitLines(b)
	// common[i][j] is the length of the longest common subsequence of x[i:], y[j:].
	common := make([][]int, len(x)+1)
	for i := range common {
		common[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var out []string
	for i, j := 0, 0; i < len(x) || j < len(y); {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out = append(out, "  "+x[i])
			i, j = i+1, j+1
		case j == len(y) || i < len(x) && common[i+1][j] >= common[i][j+1]:
			out = append(out, "- "+x[i])
			i++
		default:
			out = append(out, "+ "+y[j])
			j++
		}
	}
	return trimContext(out, 2)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func trimContext(lines []string, context int) []string {
	keep := make([]bool, len(lines))
	changed := false
	for i, line := range lines {
		if strings.HasPrefix(line, "  ") {
			continue
		}
		changed = true
		for j := max(0, i-context); j <= min(len(lines)-1, i+context); j++ {
			keep[j] = true
		}
	}
	if !changed {
		return nil
	}
	var out []string
	for i, line := range lines {
		if keep[i] {
			out = append(out, line)
		} else if i == 0 || keep[i-1] {
			out = append(out, "  ⋮")
		}
	}
	return out
}
