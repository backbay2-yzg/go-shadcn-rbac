package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"rbac/server/internal/pkg/security"
)

const (
	periodSeconds      int64 = 30
	recoveryHMACPrefix       = "hmac:v1:"
)

// GenerateSecret 生成 160-bit Base32（无填充）随机 TOTP 密钥。
func GenerateSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// CodeAt 按 RFC 6238 计算指定时刻的 6 位 TOTP 验证码（兼容带 '=' 填充的 Base32 密钥）。
func CodeAt(secret string, t time.Time) (string, error) {
	norm := strings.TrimRight(strings.ToUpper(strings.TrimSpace(secret)), "=")
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(norm)
	if err != nil {
		return "", fmt.Errorf("invalid base32 secret: %w", err)
	}
	unix := t.Unix()
	if unix < 0 {
		return "", fmt.Errorf("timestamp before unix epoch")
	}
	counter := uint64(unix / periodSeconds)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	binCode := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", binCode%1000000), nil
}

// VerifyWithStep 校验 6 位 TOTP 验证码（允许前后各 1 个 30 秒时间窗偏差），
// 并返回命中的时间步编号（供调用方按 RFC 6238 §5.2 记录防重放）。
func VerifyWithStep(secret, code string, now time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	baseStep := now.Unix() / periodSeconds
	for _, offset := range []int64{-1, 0, 1} {
		step := baseStep + offset
		if step < 0 {
			continue
		}
		expected, err := CodeAt(secret, time.Unix(step*periodSeconds, 0).UTC())
		if err == nil && subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// Verify 校验 6 位 TOTP 验证码（允许前后各 1 个 30 秒时间窗时钟偏差）。
func Verify(secret, code string, now time.Time) bool {
	_, ok := VerifyWithStep(secret, code, now)
	return ok
}

// OTPAuthURI 构造兼容 Google Authenticator / 1Password / Microsoft Authenticator 的 URI。
func OTPAuthURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return fmt.Sprintf("otpauth://totp/%s?%s", label, q.Encode())
}

// GenerateRecoveryCodes 生成 n 组一次性恢复码（XXXX-XXXX）并返回明文与 SHA-256 哈希切片。
// 推荐使用 GenerateRecoveryCodesWithKey（带服务端密钥的 HMAC-SHA256 摘要）。
func GenerateRecoveryCodes(n int) (plain []string, hashes []string) {
	return GenerateRecoveryCodesWithKey(n, "")
}

// GenerateRecoveryCodesWithKey 生成 n 组一次性恢复码并返回明文与带密钥 HMAC-SHA256 哈希切片。
// 当 key 为空时退回兼容的无盐 SHA-256 摘要。
func GenerateRecoveryCodesWithKey(n int, key string) (plain []string, hashes []string) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	plain = make([]string, n)
	hashes = make([]string, n)
	b := make([]byte, 8)
	for i := 0; i < n; i++ {
		_, _ = rand.Read(b)
		var sb strings.Builder
		for j := 0; j < 8; j++ {
			if j == 4 {
				sb.WriteByte('-')
			}
			sb.WriteByte(alphabet[int(b[j])%len(alphabet)])
		}
		code := sb.String()
		plain[i] = code
		hashes[i] = HashRecoveryCodeWithKey(code, key)
	}
	return plain, hashes
}

// HashRecoveryCode 计算恢复码的兼容 SHA-256 摘要。
func HashRecoveryCode(code string) string {
	return security.SHA256Hex(normalizeRecoveryCode(code))
}

// HashRecoveryCodeWithKey 使用服务端密钥计算恢复码的 HMAC-SHA256 摘要（前缀 hmac:v1:），
// 防止数据库泄露后的离线彩虹表/暴力破解；key 为空时退回 HashRecoveryCode。
func HashRecoveryCodeWithKey(code, key string) string {
	if key == "" {
		return HashRecoveryCode(code)
	}
	norm := normalizeRecoveryCode(code)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("rbac:mfa-recovery:v1:"))
	mac.Write([]byte(norm))
	return recoveryHMACPrefix + hex.EncodeToString(mac.Sum(nil))
}

// VerifyRecoveryCode 以常量时间校验恢复码是否匹配已存储摘要（同时兼容 hmac:v1: 与旧版纯 SHA-256）。
func VerifyRecoveryCode(code, storedHash, key string) bool {
	if storedHash == "" {
		return false
	}
	var expected string
	if strings.HasPrefix(storedHash, recoveryHMACPrefix) {
		if key == "" {
			return false
		}
		expected = HashRecoveryCodeWithKey(code, key)
	} else {
		expected = HashRecoveryCode(code)
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(storedHash)) == 1
}

func normalizeRecoveryCode(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
}
