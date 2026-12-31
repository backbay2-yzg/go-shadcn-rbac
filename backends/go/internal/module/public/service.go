package public

import (
	"context"
	"strings"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/captcha"
	"rbac/server/internal/pkg/i18n"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/tenantsvc"
)

type ConfigQuery struct {
	Host string `form:"host"`
	Code string `form:"code"`
}

type ResolveTenantQuery struct {
	Host string `form:"host"`
	Code string `form:"code"`
}

type PublicConfig struct {
	AppName          string            `json:"appName"`
	Version          string            `json:"version"`
	TenantEnabled    bool              `json:"tenantEnabled"`
	DemoMode         bool              `json:"demoMode"`
	Features         []string          `json:"features"`
	DefaultLocale    string            `json:"defaultLocale"`
	SupportedLocales []string          `json:"supportedLocales"`
	Params           map[string]string `json:"params"`
}

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func extractBearerToken(header string) (string, bool) {
	header = strings.TrimSpace(header)
	if len(header) < 7 || !strings.EqualFold(header[:7], "Bearer ") {
		return "", false
	}
	tok := strings.TrimSpace(header[7:])
	return tok, tok != ""
}

func (s *Service) authenticatedTenantID(ctx context.Context, authHeader string) types.ID {
	if s.app == nil || s.app.JWT == nil || s.app.Session == nil {
		return 0
	}
	token, ok := extractBearerToken(authHeader)
	if !ok {
		return 0
	}
	claims, err := s.app.JWT.Parse(token)
	if err != nil {
		return 0
	}
	if s.app.Session.IsRevoked(ctx, claims.SessionID) {
		return 0
	}
	if err := s.app.Tenants.CheckActive(ctx, claims.TenantID); err != nil {
		return 0
	}
	return claims.TenantID
}

// Config 组装前端启动所需的公开配置（按 host/code 或有效登录态解析对应租户白名单参数）。
func (s *Service) Config(ctx context.Context, host, code, authHeader string) *PublicConfig {
	tid := s.app.Tenants.DefaultID()
	if s.app.Tenants.Enabled() {
		if host != "" || code != "" {
			if res, err := s.app.Tenants.Resolve(ctx, host, code); err == nil && res.Matched {
				if t, err := s.app.Tenants.FindActiveByCode(ctx, res.TenantCode); err == nil && t != nil {
					tid = t.ID
				}
			} else if host == "" {
				// 已登录态即使关闭登录前 code 解析器（如仅 subdomain），仍允许凭有效 JWT 读取当前租户公开配置
				if authTID := s.authenticatedTenantID(ctx, authHeader); authTID != 0 {
					if t, err := s.app.Tenants.Get(ctx, authTID); err == nil && t != nil && strings.EqualFold(t.Code, strings.TrimSpace(code)) {
						tid = authTID
					}
				}
			}
		} else if authTID := s.authenticatedTenantID(ctx, authHeader); authTID != 0 {
			tid = authTID
		}
	}
	params := s.app.Configs.PublicParams(ctx, tid)
	appName := s.app.Cfg.App.Name
	if v := strings.TrimSpace(params["sys.app.name"]); v != "" {
		appName = v
	}
	return &PublicConfig{
		AppName:          appName,
		Version:          s.app.Cfg.App.Version,
		TenantEnabled:    s.app.Tenants.Enabled(),
		DemoMode:         s.app.Cfg.IsDemo(),
		Features:         s.app.Features.EnabledList(),
		DefaultLocale:    i18n.DefaultLocale,
		SupportedLocales: i18n.SupportedLocales(),
		Params:           params,
	}
}

func (s *Service) ResolveTenant(ctx context.Context, host, code string) (*tenantsvc.ResolveResult, error) {
	return s.app.Tenants.Resolve(ctx, host, code)
}

func (s *Service) Captcha(ctx context.Context) (*captcha.Challenge, error) {
	return s.app.Captcha.Generate(ctx)
}
