package totp

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPGenerateAndVerify(t *testing.T) {
	// RFC 6238 SHA1 test secret: "12345678901234567890" -> GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ
	const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	code, err := CodeAt(rfcSecret, time.Unix(59, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if code != "287082" {
		t.Fatalf("RFC 6238 vector at t=59: want 287082, got %s", code)
	}
	// Padded base32 secret tolerated
	paddedCode, err := CodeAt(rfcSecret+"====", time.Unix(59, 0).UTC())
	if err != nil || paddedCode != "287082" {
		t.Fatalf("padded base32 failed: %q, %v", paddedCode, err)
	}

	sec, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	cur, err := CodeAt(sec, now)
	if err != nil {
		t.Fatal(err)
	}
	step, ok := VerifyWithStep(sec, cur, now)
	if !ok || step != now.Unix()/30 {
		t.Fatalf("VerifyWithStep = (%d, %v), want (%d, true)", step, ok, now.Unix()/30)
	}
	if !Verify(sec, cur, now.Add(25*time.Second)) {
		t.Fatal("expected +25s skew to verify")
	}
	if Verify(sec, "000000", now) && cur != "000000" {
		t.Fatal("expected invalid code to fail")
	}
	uri := OTPAuthURI("RBAC Admin", "alice", sec)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+sec) {
		t.Fatalf("unexpected otpauth uri: %s", uri)
	}
	plain, hashes := GenerateRecoveryCodes(8)
	if len(plain) != 8 || len(hashes) != 8 || HashRecoveryCode(plain[0]) != hashes[0] {
		t.Fatal("recovery codes mismatch")
	}
	key := "server-mfa-hmac-key-0123456789abcdef"
	plainK, hashesK := GenerateRecoveryCodesWithKey(4, key)
	if !strings.HasPrefix(hashesK[0], "hmac:v1:") {
		t.Fatalf("expected hmac:v1: prefix, got %q", hashesK[0])
	}
	if !VerifyRecoveryCode(plainK[0], hashesK[0], key) {
		t.Fatal("expected keyed recovery code to verify")
	}
	if VerifyRecoveryCode(plainK[0], hashesK[0], "wrong-key") {
		t.Fatal("expected wrong key to fail verification")
	}
	// Legacy SHA-256 hash still verifies
	if !VerifyRecoveryCode(plain[0], hashes[0], key) {
		t.Fatal("expected legacy recovery code hash to verify")
	}
}
