package captcha

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"rbac/server/internal/infra/cache"
	"rbac/server/internal/pkg/netguard"
)

const (
	defaultTTL = 5 * time.Minute
	alphabet   = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
)

// Challenge 返回给前端的验证码挑战。
type Challenge struct {
	CaptchaID string `json:"captchaId"`
	ImageData string `json:"imageData"`
	ExpiresIn int    `json:"expiresIn"`
}

// Provider 验证码提供方接口（内置图形验证码 / 可选 Turnstile）。
type Provider interface {
	Generate(ctx context.Context) (*Challenge, error)
	Verify(ctx context.Context, captchaID, code, remoteIP string) bool
}

// ImageProvider 零依赖内置 SVG 图形验证码（答案保存在 Cache 中，一次性消费）。
type ImageProvider struct {
	cache cache.Cache
	ttl   time.Duration
}

func NewImageProvider(c cache.Cache) *ImageProvider {
	return &ImageProvider{cache: c, ttl: defaultTTL}
}

func (p *ImageProvider) Generate(ctx context.Context) (*Challenge, error) {
	id, err := randomHex(12)
	if err != nil {
		return nil, err
	}
	code, err := randomCode(4)
	if err != nil {
		return nil, err
	}
	if err := p.cache.Set(ctx, cacheKey(id), strings.ToLower(code), p.ttl); err != nil {
		return nil, err
	}
	svg := renderSVG(code)
	dataURI := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	return &Challenge{
		CaptchaID: id,
		ImageData: dataURI,
		ExpiresIn: int(p.ttl.Seconds()),
	}, nil
}

// Verify 校验图形验证码；通过原子 GetDel 立即消费删除，防止并发重放。
func (p *ImageProvider) Verify(ctx context.Context, captchaID, code, _ string) bool {
	captchaID = strings.TrimSpace(captchaID)
	code = strings.ToLower(strings.TrimSpace(code))
	if captchaID == "" || code == "" {
		return false
	}
	expected, ok, err := p.cache.GetDel(ctx, cacheKey(captchaID))
	if err != nil || !ok || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1
}

// PeekAnswerForTest 仅用于测试读取缓存中的验证码答案。
func PeekAnswerForTest(ctx context.Context, c cache.Cache, captchaID string) (string, bool) {
	v, ok, _ := c.Get(ctx, cacheKey(captchaID))
	return v, ok
}

func cacheKey(id string) string { return "captcha:" + id }

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomCode(n int) (string, error) {
	var b strings.Builder
	b.Grow(n)
	max := big.NewInt(int64(len(alphabet)))
	for i := 0; i < n; i++ {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[idx.Int64()])
	}
	return b.String(), nil
}

func randRange(min, max int) int {
	if max <= min {
		return min
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	if err != nil {
		return min
	}
	return min + int(n.Int64())
}

func renderSVG(code string) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40" viewBox="0 0 120 40">`)
	b.WriteString(`<rect width="120" height="40" rx="6" fill="#f4f6f8"/>`)
	colors := []string{"#2563eb", "#0f766e", "#7c3aed", "#b45309", "#be123c"}
	// 干扰线
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="1" opacity="0.35"/>`,
			randRange(0, 30), randRange(4, 36), randRange(90, 120), randRange(4, 36), colors[randRange(0, len(colors)-1)])
	}
	// 干扰点
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="1.2" fill="%s" opacity="0.4"/>`,
			randRange(4, 116), randRange(4, 36), colors[randRange(0, len(colors)-1)])
	}
	// 字符
	for i, ch := range code {
		x := 16 + i*24 + randRange(-2, 2)
		y := 27 + randRange(-3, 3)
		rot := randRange(-18, 18)
		col := colors[randRange(0, len(colors)-1)]
		fmt.Fprintf(&b,
			`<text x="%d" y="%d" font-family="monospace,sans-serif" font-size="22" font-weight="700" fill="%s" transform="rotate(%d %d %d)">%c</text>`,
			x, y, col, rot, x, y, ch)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// TurnstileProvider Cloudflare Turnstile 可选驱动（仅在配置密钥后启用）。
type TurnstileProvider struct {
	secret     string
	httpClient *http.Client
}

func NewTurnstileProvider(secret string) *TurnstileProvider {
	return &TurnstileProvider{
		secret:     secret,
		httpClient: netguard.SharedHTTPClient(5*time.Second, false, true),
	}
}

func (p *TurnstileProvider) Generate(_ context.Context) (*Challenge, error) {
	return &Challenge{CaptchaID: "turnstile", ImageData: "", ExpiresIn: 300}, nil
}

func (p *TurnstileProvider) Verify(ctx context.Context, _, token, remoteIP string) bool {
	if p.secret == "" || strings.TrimSpace(token) == "" {
		return false
	}
	form := url.Values{"secret": {p.secret}, "response": {strings.TrimSpace(token)}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := p.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	var body struct {
		Success bool `json:"success"`
	}
	return json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body) == nil && body.Success
}
