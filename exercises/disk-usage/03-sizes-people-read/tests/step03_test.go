package main

import "testing"

func TestSizesPeopleRead(t *testing.T) {
	cases := []struct {
		name  string
		bytes int64
		want  string
	}{
		{"a small file is shown in whole bytes", 512, "512 B"},
		{"999 bytes are still bytes", 999, "999 B"},
		{"1000 bytes make a kilobyte", 1000, "1.0 KB"},
		{"there is one digit after the point", 1500, "1.5 KB"},
		{"that digit is rounded, not cut off", 7_480_000, "7.5 MB"},
		{"a thousand megabytes make a gigabyte", 2_000_000_000, "2.0 GB"},
		{"a large disk is shown in terabytes", 16_000_000_000_000, "16.0 TB"},
		{"a size just under a unit stays below it", 999_900, "999.9 KB"},
		{"a size that rounds up to 1000 KB is 1.0 MB", 999_999, "1.0 MB"},
		{"a size that rounds up to 1000 MB is 1.0 GB", 999_990_000, "1.0 GB"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Human(c.bytes); got != c.want {
				t.Errorf("Human(%d) = %q, want %q", c.bytes, got, c.want)
			}
		})
	}
}
