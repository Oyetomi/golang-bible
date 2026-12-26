package main

import (
	"fmt"
	"slices"
	"strings"
)

func demoSearch() error {
	fmt.Printf("%d passages, %d questions, useful passages found in the first 3 results\n\n", len(guide), len(questions))
	fmt.Printf("%-33s", "question")
	for _, s := range searches {
		fmt.Printf("  %-15s", s.Name)
	}
	fmt.Println()
	for _, q := range questions {
		fmt.Printf("%-33s", q.Text)
		for _, s := range searches {
			got := s.Run(q.Text)
			got = got[:min(3, len(got))]
			var marks []string
			for _, id := range q.Useful {
				if at := slices.Index(got, id); at >= 0 {
					marks = append(marks, fmt.Sprintf("%s #%d", id, at+1))
				} else {
					marks = append(marks, "-")
				}
			}
			fmt.Printf("  %-15s", strings.Join(marks, " "))
		}
		fmt.Println()
	}
	fmt.Println()
	for _, k := range []int{1, 3, 5} {
		fmt.Printf("%-33s", fmt.Sprintf("recall@%d", k))
		for _, s := range searches {
			fmt.Printf("  %-15.3f", recallAt(k, s.Run))
		}
		fmt.Println()
	}
	return nil
}
