package main

import "fmt"

// Human writes a number of bytes the way people say it, such as "1.5 KB".
func Human(bytes int64) string {
	if bytes < 1000 {
		return fmt.Sprintf("%d B", bytes)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	size, unit := float64(bytes)/1000, 0
	// From 999.95, one digit after the point would print 1000.0.
	for size >= 999.95 && unit < len(units)-1 {
		size /= 1000
		unit++
	}
	return fmt.Sprintf("%.1f %s", size, units[unit])
}
