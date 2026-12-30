package security

import (
	"testing"
	"time"
)

func TestValidatePassword(t *testing.T) {
	if msg := ValidatePassword("12345", PasswordPolicy{MinLength: 6}); msg == "" {
		t.Fatal("expected min length failure")
	}
	if msg := ValidatePassword("123456", PasswordPolicy{MinLength: 6}); msg != "" {
		t.Fatalf("unexpected failure: %s", msg)
	}
	if msg := ValidatePassword("1234567", PasswordPolicy{MinLength: 8}); msg == "" {
		t.Fatal("expected min length 8 failure")
	}
	if msg := ValidatePassword("abcdefgh", PasswordPolicy{MinLength: 8, RequireComplexity: true}); msg == "" {
		t.Fatal("expected complexity failure for lowercase only")
	}
	if msg := ValidatePassword("Abcdefgh", PasswordPolicy{MinLength: 8, RequireComplexity: true}); msg == "" {
		t.Fatal("expected complexity failure without digit")
	}
	if msg := ValidatePassword("Abcdefg1", PasswordPolicy{MinLength: 8, RequireComplexity: true}); msg != "" {
		t.Fatalf("unexpected failure: %s", msg)
	}
	// 25 CJK chars = 75 bytes (> 72-byte bcrypt limit) must be rejected
	longCJK := "密码测试密码测试密码测试密码测试密码测试密码测试密"
	if msg := ValidatePassword(longCJK, PasswordPolicy{MinLength: 6}); msg == "" {
		t.Fatal("expected >72 byte password rejection")
	}
}

func TestNeedsPasswordChange(t *testing.T) {
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	if !NeedsPasswordChange(true, nil, 0, now) {
		t.Fatal("mustChange=true should require change")
	}
	recent := now.Add(-10 * 24 * time.Hour)
	if NeedsPasswordChange(false, &recent, 30, now) {
		t.Fatal("10 days old should not expire at maxAge=30")
	}
	old := now.Add(-31 * 24 * time.Hour)
	if !NeedsPasswordChange(false, &old, 30, now) {
		t.Fatal("31 days old should expire at maxAge=30")
	}
	if NeedsPasswordChange(false, &old, 0, now) {
		t.Fatal("maxAge=0 should never expire")
	}
	if !NeedsPasswordChange(false, nil, 30, now) {
		t.Fatal("nil pwdChangedAt with maxAge>0 should require password change")
	}
	if NeedsPasswordChange(false, nil, 0, now) {
		t.Fatal("nil pwdChangedAt with maxAge=0 should not require change")
	}
	// Large maxAgeDays must not overflow duration
	if NeedsPasswordChange(false, &recent, 200000, now) {
		t.Fatal("very large maxAgeDays should not overflow and falsely expire")
	}
}
