package strx

import (
	"testing"
	"unicode/utf8"
)

func TestTruncateUTF8(t *testing.T) {
	if got := TruncateUTF8("hello", 10); got != "hello" {
		t.Fatalf("got %q", got)
	}
	if got := TruncateUTF8("hello", 0); got != "" {
		t.Fatalf("got %q", got)
	}
	// Each Chinese rune is 3 bytes: "你好世界" = 12 bytes
	in := "你好世界"
	for max := 0; max <= 14; max++ {
		got := TruncateUTF8(in, max)
		if !utf8.ValidString(got) {
			t.Fatalf("max=%d produced invalid UTF-8: %x", max, []byte(got))
		}
		if len(got) > max {
			t.Fatalf("max=%d len=%d exceeds limit", max, len(got))
		}
	}
	if got := TruncateUTF8(in, 5); got != "你" {
		t.Fatalf("max=5 want %q, got %q", "你", got)
	}
	if got := TruncateUTF8(in, 6); got != "你好" {
		t.Fatalf("max=6 want %q, got %q", "你好", got)
	}
	if got := TruncateUTF8("a中b", 3); got != "a" {
		t.Fatalf("max=3 want %q, got %q", "a", got)
	}
	if got := TruncateUTF8("a中b", 4); got != "a中" {
		t.Fatalf("max=4 want %q, got %q", "a中", got)
	}
}
