package tenantsvc

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/types"
)

// FeatureTenant 多租户功能开关名（对应菜单 feature 与契约 x-feature）。
const FeatureTenant = "tenant"

// Service 租户开关、识别与状态检查。
type Service struct {
	cfg   config.TenantConfig
	cache cache.Cache
}

func New(cfg config.TenantConfig, c cache.Cache) *Service {
	return &Service{cfg: cfg, cache: c}
}

// Enabled 多租户是否开启。
func (s *Service) Enabled() bool { return s.cfg.Enabled }

// DefaultID 默认租户（多租户关闭时唯一租户；开启时为平台租户）。
func (s *Service) DefaultID() types.ID { return types.ID(s.cfg.DefaultTenantID) }

// IsPlatform 是否为平台租户。
func (s *Service) IsPlatform(id types.ID) bool { return id == s.DefaultID() }

// FeatureEnabled 功能开关是否开启。空字符串表示不依赖任何开关。
func (s *Service) FeatureEnabled(feature string) bool {
	switch feature {
	case "":
		return true
	case FeatureTenant:
		return s.cfg.Enabled
	default:
		return true
	}
}

func cacheKey(id types.ID) string { return "tenant:" + id.String() }

// Get 按 ID 获取租户（缓存 60 秒）。
func (s *Service) Get(ctx context.Context, id types.ID) (*model.Tenant, error) {
	if v, ok, _ := s.cache.Get(ctx, cacheKey(id)); ok {
		var t model.Tenant
		if json.Unmarshal([]byte(v), &t) == nil {
			return &t, nil
		}
	}
	var t model.Tenant
	if err := db.From(ctx).First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("租户")
		}
		return nil, err
	}
	if b, err := json.Marshal(t); err == nil {
		_ = s.cache.Set(ctx, cacheKey(id), string(b), time.Minute)
	}
	return &t, nil
}

// Invalidate 清除租户缓存（修改租户后调用）。
func (s *Service) Invalidate(ctx context.Context, id types.ID) {
	_ = s.cache.Del(ctx, cacheKey(id))
}

// CheckActive 租户可用性检查：停用或过期返回 40301。
func (s *Service) CheckActive(ctx context.Context, id types.ID) error {
	if !s.cfg.Enabled {
		if id != s.DefaultID() {
			// 多租户已关闭，但令牌属于其他租户（例如关闭前签发）
			return errs.ErrSessionInvalid
		}
		return nil
	}
	t, err := s.Get(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return errs.ErrTenantDisabled
		}
		return err
	}
	if !t.Active(time.Now()) {
		return errs.ErrTenantDisabled
	}
	return nil
}

// FindActiveByCode 按编码查找可用租户；找不到或不可用返回 nil。
func (s *Service) FindActiveByCode(ctx context.Context, code string) (*model.Tenant, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return nil, nil
	}
	var t model.Tenant
	err := db.From(ctx).Where("code = ?", code).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !t.Active(time.Now()) {
		return nil, nil
	}
	return &t, nil
}

// ResolveResult 登录前租户识别结果。
type ResolveResult struct {
	Matched    bool   `json:"matched"`
	Source     string `json:"source"` // disabled | subdomain | code | none
	TenantCode string `json:"tenantCode,omitempty"`
	TenantName string `json:"tenantName,omitempty"`
}

// Resolve 按配置的识别链（subdomain、code）识别租户。
// 为防止枚举，不存在与不可用返回相同结果。
func (s *Service) Resolve(ctx context.Context, host, code string) (*ResolveResult, error) {
	if !s.cfg.Enabled {
		return &ResolveResult{Matched: false, Source: "disabled"}, nil
	}
	for _, r := range s.cfg.Resolvers {
		var candidate string
		switch r {
		case "subdomain":
			candidate = s.subdomainOf(host)
		case "code":
			candidate = code
		}
		if candidate == "" {
			continue
		}
		t, err := s.FindActiveByCode(ctx, candidate)
		if err != nil {
			return nil, err
		}
		if t != nil {
			return &ResolveResult{Matched: true, Source: r, TenantCode: t.Code, TenantName: t.Name}, nil
		}
	}
	return &ResolveResult{Matched: false, Source: "none"}, nil
}

// subdomainOf 从 host 中提取 baseDomain 下的一级子域名，如 acme.app.example.com -> acme。
func (s *Service) subdomainOf(host string) string {
	base := strings.ToLower(strings.TrimSpace(s.cfg.BaseDomain))
	if base == "" || host == "" {
		return ""
	}
	h := strings.ToLower(strings.TrimSpace(host))
	if hp, _, err := net.SplitHostPort(h); err == nil {
		h = hp
	}
	suffix := "." + base
	if !strings.HasSuffix(h, suffix) {
		return ""
	}
	sub := strings.TrimSuffix(h, suffix)
	if sub == "" || strings.Contains(sub, ".") || sub == "www" {
		return ""
	}
	return sub
}

// ResolveForLogin 登录时确定租户：关闭多租户 -> 默认租户；编码为空 -> 平台租户；否则按编码查找可用租户。
// 找不到时返回 40103（与账号密码错误相同，防止枚举）。
func (s *Service) ResolveForLogin(ctx context.Context, code string) (*model.Tenant, error) {
	if !s.cfg.Enabled || strings.TrimSpace(code) == "" {
		t, err := s.Get(ctx, s.DefaultID())
		if err != nil {
			return nil, err
		}
		return t, nil
	}
	t, err := s.FindActiveByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errs.ErrBadCredentials
	}
	return t, nil
}
