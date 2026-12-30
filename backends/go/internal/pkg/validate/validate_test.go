package validate

import "testing"

func TestMatchInternationalPhone(t *testing.T) {
	valid := []string{
		"",
		"+1-415-555-0199",
		"+44 20 7946 0958",
		"+86 138 0013 8000",
		"13800138000",
		"(021) 5555-6666",
		"+81.3.1234.5678",
	}
	for _, p := range valid {
		if !matchInternationalPhone(p) {
			t.Errorf("expected phone %q to be valid", p)
		}
	}
	invalid := []string{
		"12345",
		"abc-123456",
		"123+456789",
		"------",
		"+123456789012345678901",
	}
	for _, p := range invalid {
		if matchInternationalPhone(p) {
			t.Errorf("expected phone %q to be invalid", p)
		}
		if IsValidPhone(p) {
			t.Errorf("expected IsValidPhone(%q) to be false", p)
		}
	}
	if IsValidPhone("") {
		t.Error("expected IsValidPhone(\"\") to be false")
	}
	if !IsValidPhone("+1-415-555-0199") {
		t.Error("expected IsValidPhone valid E.164 to be true")
	}
}
