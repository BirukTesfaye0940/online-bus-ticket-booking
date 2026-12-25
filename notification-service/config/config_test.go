package config

import (
	"testing"
	"time"
)

func TestParseReminderOffsets(t *testing.T) {
	t.Run("parses default comma separated list", func(t *testing.T) {
		offsets, err := ParseReminderOffsets("24h, 1h")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(offsets) != 2 || offsets[0] != 24*time.Hour || offsets[1] != time.Hour {
			t.Fatalf("unexpected offsets: %v", offsets)
		}
	})

	t.Run("empty string returns empty slice", func(t *testing.T) {
		offsets, err := ParseReminderOffsets("   ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(offsets) != 0 {
			t.Fatalf("expected empty offsets, got %v", offsets)
		}
	})

	t.Run("rejects invalid or non-positive duration", func(t *testing.T) {
		if _, err := ParseReminderOffsets("tomorrow"); err == nil {
			t.Fatal("expected error for invalid duration")
		}
		if _, err := ParseReminderOffsets("0s"); err == nil {
			t.Fatal("expected error for zero duration")
		}
		if _, err := ParseReminderOffsets("-1h"); err == nil {
			t.Fatal("expected error for negative duration")
		}
	})
}
