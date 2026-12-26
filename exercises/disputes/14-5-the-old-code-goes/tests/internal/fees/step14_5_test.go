package fees_test

import (
	"bytes"
	"testing"
	"time"

	"meridian/internal/fees"
)

func TestTheSwitchIsGone(t *testing.T) {
	run := time.Date(2027, time.March, 2, 0, 30, 0, 0, time.UTC)
	night := fees.Night{Run: run}
	for i, id := range []string{"M-4", "M-9", "M-14", "M-21"} {
		night.Disputes = append(night.Disputes, dispute(func(d *fees.Dispute) {
			d.ID, d.MerchantID = "D-"+string(rune('1'+i)), id
		}))
	}
	// M-21 is the test shop. It pays nothing and has no line.
	const want = "H;2027-03-02;4\nD-1;M-4;1500\nD-2;M-9;900\nD-3;M-14;1500\nT;3900\n"

	for _, tc := range []struct{ name, setting string }{
		{"with the last setting, 100, everybody is charged", "100"},
		{"a forgotten setting of 0 doesn't make every dispute free", "0"},
		{"a backup that brings back a setting of 50 changes no fee", "50"},
		{"a new server without the setting charges everybody", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FEES_SHARE", tc.setting)
			var file bytes.Buffer
			if err := fees.RunNight(night, &file); err != nil {
				t.Fatalf("RunNight with FEES_SHARE=%q returned the error %v; the setting shouldn't matter any more", tc.setting, err)
			}
			if got := file.String(); got != want {
				t.Errorf("with FEES_SHARE=%q the file is\n%swant\n%s", tc.setting, got, want)
			}
		})
	}
}
