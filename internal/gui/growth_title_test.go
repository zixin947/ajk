package gui

import "testing"

func TestGrowthTitle(t *testing.T) {
	for n, want := range map[int64]string{30 << 30: "32.2 GB", 2 << 30: "2.1 GB", 2250000000: "2.3 GB", 100500000000: "101 GB", 999500000000: "1.0 TB"} {
		for zh, prefix := range map[bool]string{true: "Codex 的占用增加了 ", false: "Codex grew by "} {
			if got := growthTitle("Codex", n, zh); got != prefix+want {
				t.Errorf("got %q, want %q", got, prefix+want)
			}
		}
	}
}
