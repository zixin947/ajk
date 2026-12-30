package gui

import (
	"testing"
	"time"
)

func TestScanTimePrecision(t *testing.T) {
	at := time.Date(2026, 1, 1, 1, 1, 1, 234500000, time.UTC)
	for _, platform := range []string{"darwin", "linux", "windows"} {
		stamp := scanStamp(platform, at)
		want := at.Format(time.RFC3339)
		if platform == "darwin" {
			want = at.Format(time.RFC3339Nano)
		}
		if stamp != want {
			t.Errorf("%s got %s", platform, stamp)
		}
	}
}
