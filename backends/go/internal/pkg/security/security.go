package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"rbac/server/internal/pkg/types"
)

// HashPassword 生成 bcrypt 哈希。
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword 校验密码。
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// RandomToken 生成 URL 安全的随机令牌。
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// SHA256Hex 计算字符串的 SHA-256 十六进制摘要（用于刷新令牌与能力令牌摘要）。
func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// SHA256BytesHex 计算字节切片的 SHA-256 十六进制摘要（避免大缓冲区转 string 拷贝）。
func SHA256BytesHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Claims 访问令牌载荷。只放身份信息，不放权限列表。
type Claims struct {
	TenantID     types.ID `json:"tid"`
	UserID       types.ID `json:"uid"`
	SessionID    types.ID `json:"sid"`
	Username     string   `json:"usr"`
	Impersonated bool     `json:"imp,omitempty"`
	jwt.RegisteredClaims
}

// ErrTokenExpired 令牌过期。
var ErrTokenExpired = errors.New("token expired")

// JWT 访问令牌签发与校验（HS256）。
type JWT struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

func NewJWT(secret, issuer string, ttl time.Duration) *JWT {
	return &JWT{secret: []byte(secret), issuer: issuer, ttl: ttl}
}

// TTL 访问令牌有效期。
func (j *JWT) TTL() time.Duration { return j.ttl }

// Sign 签发访问令牌。
func (j *JWT) Sign(c Claims) (string, error) {
	now := time.Now()
	c.RegisteredClaims = jwt.RegisteredClaims{
		Issuer:    j.issuer,
		Subject:   c.UserID.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(j.ttl)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(j.secret)
}

// Parse 校验并解析访问令牌。过期时返回 ErrTokenExpired。
func (j *JWT) Parse(token string) (*Claims, error) {
	c := &Claims{}
	_, err := jwt.ParseWithClaims(token, c, func(t *jwt.Token) (any, error) {
		return j.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(j.issuer))
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, err
	}
	if c.TenantID <= 0 || c.UserID <= 0 || c.SessionID <= 0 {
		return nil, errors.New("invalid token claims")
	}
	return c, nil
}
