package security

import (
	"strings"
	"testing"
)

func TestEncryptDecryptString(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	plain := `{"endpoint":"https://s3.example.com","secretAccessKey":"top-secret"}`

	enc, err := EncryptString(secret, plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !strings.HasPrefix(enc, "enc:v1:") || strings.Contains(enc, "top-secret") {
		t.Fatalf("unexpected ciphertext: %s", enc)
	}
	dec, err := DecryptString(secret, enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if dec != plain {
		t.Fatalf("got %q, want %q", dec, plain)
	}
	// Wrong secret fails
	if _, err := DecryptString("wrong-secret-0123456789abcdef0123", enc); err == nil {
		t.Fatal("expected decryption failure with wrong secret")
	}
	// Plaintext passthrough for legacy seed rows
	legacy, err := DecryptString(secret, `{"basePath":"./uploads"}`)
	if err != nil || legacy != `{"basePath":"./uploads"}` {
		t.Fatalf("legacy passthrough = %q, %v", legacy, err)
	}
	// Empty key rejected
	if _, err := EncryptString("", "abc"); err == nil {
		t.Fatal("expected error for empty encryption key")
	}
	if _, err := DecryptString("", enc); err == nil {
		t.Fatal("expected error for empty decryption key")
	}
	// Domain-separated DeriveKey
	k1 := DeriveKey(secret, "rbac:encryption:v1")
	k2 := DeriveKey(secret, "rbac:mfa-recovery:v1")
	if k1 == "" || k1 == secret || k1 == k2 {
		t.Fatalf("unexpected derived keys: %q vs %q", k1, k2)
	}
	// Unknown enc: version prefix rejected
	if _, err := DecryptString(secret, "enc:v2:abc"); err == nil {
		t.Fatal("expected unknown enc: prefix to fail decryption")
	}

	// Generic EncryptJSON / DecryptJSON roundtrip
	type sampleCfg struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	encJSON, err := EncryptJSON(secret, sampleCfg{Host: "smtp.example.com", Port: 587})
	if err != nil {
		t.Fatalf("EncryptJSON: %v", err)
	}
	gotCfg, err := DecryptJSON[sampleCfg](secret, encJSON)
	if err != nil || gotCfg.Host != "smtp.example.com" || gotCfg.Port != 587 {
		t.Fatalf("DecryptJSON = %+v, %v", gotCfg, err)
	}
}

func TestJWTClaimsValidationAndImpersonated(t *testing.T) {
	j := NewJWT("0123456789abcdef0123456789abcdef", "rbac-test", 3600_000_000_000)

	// Zero/negative IDs rejected on Parse
	badTok, err := j.Sign(Claims{TenantID: 1, UserID: 0, SessionID: 10, Username: "bad"})
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if _, err := j.Parse(badTok); err == nil {
		t.Fatal("expected Parse to reject zero UserID")
	}

	// Impersonated flag roundtrip
	okTok, err := j.Sign(Claims{TenantID: 2, UserID: 99, SessionID: 100, Username: "admin", Impersonated: true})
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	claims, err := j.Parse(okTok)
	if err != nil || !claims.Impersonated || claims.TenantID != 2 || claims.UserID != 99 {
		t.Fatalf("unexpected parsed claims: %+v, err=%v", claims, err)
	}
}
