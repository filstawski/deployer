package domain

import "testing"

func TestFormatSize(t *testing.T) {
	for bytes, want := range map[int64]string{
		0: "0 bytes", 1023: "1023 bytes", 1024: "1 KB", 1500: "1.5 KB", 348_160: "340 KB", 1 << 20: "1 MB", 1_023_000: "999 KB", 1_048_000: "1 MB",
		14 << 20: "14 MB", 100 << 20: "100 MB", 1 << 30: "1 GB", 3 << 29: "1.5 GB", 10<<20 - 1: "10 MB",
	} {
		if got := FormatSize(bytes); got != want {
			t.Errorf("FormatSize(%d) = %q, want %q", bytes, got, want)
		}
	}
}
