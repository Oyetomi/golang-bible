package main

import "fmt"

// Human writes a number of bytes the way people say it, such as "1.5 KB".
func Human(bytes int64) string {
	// TODO: use a larger unit from 1000 bytes up.
	return fmt.Sprintf("%d B", bytes)
}
