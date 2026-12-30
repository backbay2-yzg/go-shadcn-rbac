package cron

import (
	"testing"
	"time"
)

func TestCronParseAndMatch(t *testing.T) {
	spec, err := Parse("*/15 2-4 * * 1-5")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// 2026-12-30 is Wednesday (dow=3)
	if !spec.Matches(time.Date(2026, 12, 30, 2, 30, 0, 0, time.UTC)) {
		t.Fatal("expected match at 02:30 Wed")
	}
	if spec.Matches(time.Date(2026, 12, 30, 2, 31, 0, 0, time.UTC)) {
		t.Fatal("should not match 02:31")
	}
	if spec.Matches(time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)) {
		t.Fatal("should not match hour 5")
	}
	// 2026-12-27 is Sunday (dow=0)
	if spec.Matches(time.Date(2026, 12, 27, 3, 0, 0, 0, time.UTC)) {
		t.Fatal("should not match Sunday")
	}

	daily, err := Parse("@daily")
	if err != nil || !daily.Matches(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("@daily failed: %v", err)
	}
	if _, err := Parse("invalid cron"); err == nil {
		t.Fatal("expected error for invalid cron")
	}
	if _, err := Parse("99 * * * *"); err == nil {
		t.Fatal("expected error for out-of-range minute")
	}

	// POSIX / Vixie cron OR semantics when both dom and dow are restricted
	both, err := Parse("0 0 15 * 1") // 15th of month OR every Monday
	if err != nil {
		t.Fatalf("parse both: %v", err)
	}
	// 2026-12-15 is Tuesday (dom=15, dow=2) -> should match
	if !both.Matches(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expected dom=15 (Tuesday) to match 0 0 15 * 1")
	}
	// 2026-12-21 is Monday (dom=21, dow=1) -> should match
	if !both.Matches(time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expected Monday (21st) to match 0 0 15 * 1")
	}
	// 2026-12-22 is Tuesday (dom=22, dow=2) -> should NOT match
	if both.Matches(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expected Tuesday 22nd not to match 0 0 15 * 1")
	}
}
