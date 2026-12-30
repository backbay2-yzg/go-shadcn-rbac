package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

const encPrefix = "enc:v1:"

// ErrEmptyEncryptionKey 加密或解密密钥为空。
var ErrEmptyEncryptionKey = errors.New("encryption key must not be empty")

// DeriveKey 使用 HMAC-SHA256 按用途进行域隔离密钥派生（例如从 jwt.secret 派生配置加密密钥）。
func DeriveKey(masterSecret, purpose string) string {
	mac := hmac.New(sha256.New, []byte(masterSecret))
	mac.Write([]byte(purpose))
	return hex.EncodeToString(mac.Sum(nil))
}

// EncryptString 使用 AES-256-GCM 加密明文字符串，输出 enc:v1:<base64>。
func EncryptString(secret, plaintext string) (string, error) {
	if secret == "" {
		return "", ErrEmptyEncryptionKey
	}
	if plaintext == "" {
		return "", nil
	}
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encPrefix + base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptString 解密 enc:v1: 前缀的密文；未知 enc: 版本前缀将报错拒绝；无 enc: 前缀视为兼容历史明文原样返回。
func DecryptString(secret, value string) (string, error) {
	if !strings.HasPrefix(value, encPrefix) {
		if strings.HasPrefix(value, "enc:") {
			return "", errors.New("unsupported ciphertext version")
		}
		return value, nil
	}
	if secret == "" {
		return "", ErrEmptyEncryptionKey
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, encPrefix))
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("ciphertext too short")
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// EncryptJSON 将任意值序列化为 JSON 后使用 AES-256-GCM 加密。
func EncryptJSON[T any](secret string, v T) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return EncryptString(secret, string(b))
}

// DecryptJSON 解密 JSON 密文（或兼容历史明文 JSON）并反序列化为 T；空串返回零值。
func DecryptJSON[T any](secret, value string) (T, error) {
	var out T
	if strings.TrimSpace(value) == "" {
		return out, nil
	}
	plain, err := DecryptString(secret, value)
	if err != nil {
		return out, err
	}
	if strings.TrimSpace(plain) == "" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(plain), &out); err != nil {
		return out, err
	}
	return out, nil
}
