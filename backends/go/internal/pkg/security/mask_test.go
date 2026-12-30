package security

import "testing"

func TestMaskPhoneAndEmail(t *testing.T) {
	if got := MaskPhone("13800138000"); got != "138****8000" {
		t.Fatalf("MaskPhone CN: want 138****8000, got %s", got)
	}
	if got := MaskPhone("+14155550199"); got != "+141****0199" {
		t.Fatalf("MaskPhone E164: want +141****0199, got %s", got)
	}
	if got := MaskEmail("alice@example.com"); got != "a***@example.com" {
		t.Fatalf("MaskEmail: want a***@example.com, got %s", got)
	}
	if got := MaskEmail("a@x.io"); got != "*@x.io" {
		t.Fatalf("MaskEmail 1-char: want *@x.io, got %s", got)
	}
}
