package oauth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"rbac/server/internal/pkg/netguard"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/strx"
)

// ProviderConfig 单个 OAuth2 / OIDC 提供商配置。
type ProviderConfig struct {
	Key                  string
	Type                 string // oidc | github
	Label                string
	ClientID             string
	ClientSecret         string
	AuthURL              string
	TokenURL             string
	UserInfoURL          string
	Scopes               []string
	RedirectURL          string
	AllowPrivateOutbound bool
}

// ExternalUser 从 OIDC / GitHub 解析出的统一外部身份。
type ExternalUser struct {
	OpenID        string
	UnionID       string
	Nickname      string
	Email         string
	EmailVerified bool
	Avatar        string
}

func RandomToken(bytesLen int) string {
	tok, _ := security.RandomToken(bytesLen)
	return tok
}

func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (p ProviderConfig) effectiveAuthURL() string {
	if p.AuthURL != "" {
		return p.AuthURL
	}
	if p.Type == "github" {
		return "https://github.com/login/oauth/authorize"
	}
	return ""
}

func (p ProviderConfig) effectiveTokenURL() string {
	if p.TokenURL != "" {
		return p.TokenURL
	}
	if p.Type == "github" {
		return "https://github.com/login/oauth/access_token"
	}
	return ""
}

func (p ProviderConfig) effectiveUserInfoURL() string {
	if p.UserInfoURL != "" {
		return p.UserInfoURL
	}
	if p.Type == "github" {
		return "https://api.github.com/user"
	}
	return ""
}

func (p ProviderConfig) effectiveScopes() []string {
	if len(p.Scopes) > 0 {
		return p.Scopes
	}
	if p.Type == "github" {
		return []string{"read:user", "user:email"}
	}
	return []string{"openid", "profile", "email"}
}

func (p ProviderConfig) resolveRedirectURI(override string) (string, error) {
	cfgRedirect := strings.TrimSpace(p.RedirectURL)
	override = strings.TrimSpace(override)
	if cfgRedirect != "" {
		if override != "" && override != cfgRedirect {
			return "", fmt.Errorf("oauth redirect_uri does not match configured redirectUrl")
		}
		return cfgRedirect, nil
	}
	if override == "" {
		return "", nil
	}
	u, err := url.Parse(override)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("invalid oauth redirect_uri")
	}
	return override, nil
}

// BuildAuthorizeURL 生成带 PKCE (S256) 与 state 的标准 OAuth2 授权 URL。
// 若提供商已配置 RedirectURL，则拒绝任何不匹配的 redirectURI 覆盖以防开放重定向/授权码劫持。
func (p ProviderConfig) BuildAuthorizeURL(state, verifier, redirectURI string) (string, error) {
	base := p.effectiveAuthURL()
	if base == "" {
		return "", fmt.Errorf("oauth provider %s missing authUrl", p.Key)
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("oauth provider %s has invalid authUrl", p.Key)
	}
	resolvedRedirect, err := p.resolveRedirectURI(redirectURI)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.ClientID)
	if resolvedRedirect != "" {
		q.Set("redirect_uri", resolvedRedirect)
	}
	q.Set("scope", strings.Join(p.effectiveScopes(), " "))
	q.Set("state", state)
	if verifier != "" {
		q.Set("code_challenge", PKCEChallenge(verifier))
		q.Set("code_challenge_method", "S256")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ExchangeAndFetchUser 使用授权码换取令牌并拉取外部用户资料。
func (p ProviderConfig) ExchangeAndFetchUser(ctx context.Context, code, verifier, redirectURI string) (*ExternalUser, error) {
	tokenURL := p.effectiveTokenURL()
	userInfoURL := p.effectiveUserInfoURL()
	if tokenURL == "" || userInfoURL == "" {
		return nil, fmt.Errorf("oauth provider %s missing tokenUrl or userInfoUrl", p.Key)
	}
	if _, err := netguard.ValidateURL(tokenURL, p.AllowPrivateOutbound); err != nil {
		return nil, fmt.Errorf("oauth tokenUrl blocked: %w", err)
	}
	if _, err := netguard.ValidateURL(userInfoURL, p.AllowPrivateOutbound); err != nil {
		return nil, fmt.Errorf("oauth userInfoUrl blocked: %w", err)
	}
	resolvedRedirect, err := p.resolveRedirectURI(redirectURI)
	if err != nil {
		return nil, err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", p.ClientID)
	if p.ClientSecret != "" {
		form.Set("client_secret", p.ClientSecret)
	}
	if resolvedRedirect != "" {
		form.Set("redirect_uri", resolvedRedirect)
	}
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}

	httpClient := netguard.SharedHTTPClient(10*time.Second, p.AllowPrivateOutbound, true)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	rawTok, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("oauth token exchange failed (http %d): %s", resp.StatusCode, strx.TruncateUTF8(strings.TrimSpace(string(rawTok)), 256))
	}
	var tokResp struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(rawTok, &tokResp); err != nil {
		return nil, fmt.Errorf("invalid oauth token response: %w", err)
	}
	if tokResp.AccessToken == "" {
		return nil, fmt.Errorf("oauth token exchange returned empty access_token (%s)", tokResp.Error)
	}

	uReq, err := http.NewRequestWithContext(ctx, http.MethodGet, userInfoURL, nil)
	if err != nil {
		return nil, err
	}
	uReq.Header.Set("Authorization", "Bearer "+tokResp.AccessToken)
	uReq.Header.Set("Accept", "application/json")
	uResp, err := httpClient.Do(uReq)
	if err != nil {
		return nil, err
	}
	defer uResp.Body.Close()
	rawUser, err := io.ReadAll(io.LimitReader(uResp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if uResp.StatusCode >= 300 {
		return nil, fmt.Errorf("oauth userinfo failed (http %d)", uResp.StatusCode)
	}
	var claims map[string]any
	dec := json.NewDecoder(bytes.NewReader(rawUser))
	dec.UseNumber()
	if err := dec.Decode(&claims); err != nil {
		return nil, err
	}

	strClaim := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := claims[k]; ok && v != nil {
				switch tv := v.(type) {
				case string:
					if strings.TrimSpace(tv) != "" {
						return strings.TrimSpace(tv)
					}
				case json.Number:
					if s := strings.TrimSpace(tv.String()); s != "" {
						return s
					}
				case float64:
					return strconv.FormatInt(int64(tv), 10)
				}
			}
		}
		return ""
	}

	boolClaim := func(key string) bool {
		v, ok := claims[key]
		if !ok || v == nil {
			return false
		}
		switch tv := v.(type) {
		case bool:
			return tv
		case string:
			return strings.EqualFold(strings.TrimSpace(tv), "true")
		default:
			return false
		}
	}

	openID := strClaim("sub", "id")
	if openID == "" {
		return nil, fmt.Errorf("oauth userinfo missing sub/id")
	}
	ext := &ExternalUser{
		OpenID:        openID,
		UnionID:       strClaim("unionid", "union_id"),
		Nickname:      strClaim("name", "preferred_username", "login", "nickname"),
		Email:         strClaim("email"),
		EmailVerified: boolClaim("email_verified"),
		Avatar:        strClaim("picture", "avatar_url"),
	}
	if p.Type == "github" && (ext.Email == "" || !ext.EmailVerified) {
		emailsURL := strings.TrimRight(userInfoURL, "/") + "/emails"
		if _, err := netguard.ValidateURL(emailsURL, p.AllowPrivateOutbound); err == nil {
			if email, verified, err := fetchGitHubEmail(ctx, httpClient, emailsURL, tokResp.AccessToken); err == nil && email != "" {
				ext.Email = email
				ext.EmailVerified = verified
			}
		}
	}
	return ext, nil
}

func fetchGitHubEmail(ctx context.Context, client *http.Client, emailsURL, accessToken string) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, emailsURL, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound || res.StatusCode >= 300 {
		return "", false, nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil {
		return "", false, err
	}
	var list []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return "", false, err
	}
	var fallbackVerified, fallbackPrimary string
	for _, it := range list {
		addr := strings.TrimSpace(it.Email)
		if addr == "" {
			continue
		}
		if it.Primary && it.Verified {
			return addr, true, nil
		}
		if it.Verified && fallbackVerified == "" {
			fallbackVerified = addr
		}
		if it.Primary && fallbackPrimary == "" {
			fallbackPrimary = addr
		}
	}
	if fallbackVerified != "" {
		return fallbackVerified, true, nil
	}
	return fallbackPrimary, false, nil
}
