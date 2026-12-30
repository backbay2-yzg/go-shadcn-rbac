package configsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/tenantsvc"
)

const (
	TypeString = "string"
	TypeInt    = "int"
	TypeBool   = "bool"
	TypeJSON   = "json"

	valueCacheTTL  = 10 * time.Minute
	publicCacheTTL = 5 * time.Minute
	missingSentinel = "\x00__rbac_cfg_missing__"
)

// Service 运行时参数读取服务（支持全局定义 + 租户覆盖 + 版本化缓存）。
// 读取优先级：当前租户覆盖值（仅当 overridable=true） -> 全局默认值 -> 代码 fallback。
type Service struct {
	cache   cache.Cache
	tenants *tenantsvc.Service
}

func New(c cache.Cache, t *tenantsvc.Service) *Service {
	return &Service{cache: c, tenants: t}
}

func globalVerKey() string          { return "cfgver:global" }
func tenantVerKey(id types.ID) string { return "cfgver:" + id.String() }

func (s *Service) versions(ctx context.Context, tid types.ID) (string, string) {
	gv, ok, _ := s.cache.Get(ctx, globalVerKey())
	if !ok {
		gv = "0"
	}
	tv, ok, _ := s.cache.Get(ctx, tenantVerKey(tid))
	if !ok {
		tv = "0"
	}
	return gv, tv
}

// BumpGlobal 使所有租户的参数缓存失效（修改全局定义/默认值后调用）。
func (s *Service) BumpGlobal(ctx context.Context) {
	_, _ = s.cache.Incr(ctx, globalVerKey(), 0)
}

// BumpTenant 使指定租户的参数缓存失效（修改/重置租户覆盖值后调用）。
func (s *Service) BumpTenant(ctx context.Context, tid types.ID) {
	_, _ = s.cache.Incr(ctx, tenantVerKey(tid), 0)
}

// ValidateValue 按 valueType 校验参数值合法性。
func ValidateValue(valueType, val string) error {
	switch valueType {
	case TypeString:
		return nil
	case TypeInt:
		if _, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err != nil {
			return errs.Validation(errs.FieldError{Field: "value", Message: "参数值必须是整数"})
		}
		return nil
	case TypeBool:
		v := strings.TrimSpace(val)
		if v != "true" && v != "false" {
			return errs.Validation(errs.FieldError{Field: "value", Message: "参数值必须是 true 或 false"})
		}
		return nil
	case TypeJSON:
		if !json.Valid([]byte(val)) {
			return errs.Validation(errs.FieldError{Field: "value", Message: "参数值必须是合法 JSON"})
		}
		return nil
	default:
		return errs.Validation(errs.FieldError{Field: "valueType", Message: "不支持的参数类型"})
	}
}

// Get 读取有效参数字符串值（未配置时返回 fallback）。
func (s *Service) Get(ctx context.Context, key, fallback string) string {
	tid := ctxkit.MustTenantID(ctx)
	if tid == 0 {
		tid = s.tenants.DefaultID()
	}
	gv, tv := s.versions(ctx, tid)
	ck := fmt.Sprintf("cfg:%s:%s:%s:%s", gv, tv, tid, key)
	if v, ok, _ := s.cache.Get(ctx, ck); ok {
		if v == missingSentinel {
			return fallback
		}
		return v
	}

	if !db.Ready() {
		return fallback
	}
	var cfg model.SysConfig
	err := db.From(ctx).Where("config_key = ?", key).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			_ = s.cache.Set(ctx, ck, missingSentinel, valueCacheTTL)
		}
		return fallback
	}

	val := cfg.ValueString()
	if cfg.Overridable && s.tenants.Enabled() && !s.tenants.IsPlatform(tid) {
		var ov model.TenantConfig
		tctx := ctxkit.WithTenant(ctx, tid)
		err := db.From(tctx).Where("config_key = ?", key).First(&ov).Error
		if err == nil {
			val = ov.ValueString()
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			// 数据库瞬态错误不写入长 TTL 缓存，防止租户被全局默认值长期污染
			return val
		}
	}
	_ = s.cache.Set(ctx, ck, val, valueCacheTTL)
	return val
}

// String 读取字符串参数。
func (s *Service) String(ctx context.Context, key, fallback string) string {
	return s.Get(ctx, key, fallback)
}

// Int 读取整数参数；解析失败时返回 fallback。
func (s *Service) Int(ctx context.Context, key string, fallback int) int {
	raw := strings.TrimSpace(s.Get(ctx, key, ""))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

// Bool 读取布尔参数；解析失败时返回 fallback。
func (s *Service) Bool(ctx context.Context, key string, fallback bool) bool {
	raw := strings.TrimSpace(s.Get(ctx, key, ""))
	if raw == "" {
		return fallback
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return b
}

// JSON 读取 JSON 参数并反序列化到 dst。
func (s *Service) JSON(ctx context.Context, key string, dst any) error {
	raw := strings.TrimSpace(s.Get(ctx, key, ""))
	if raw == "" {
		return nil
	}
	return json.Unmarshal([]byte(raw), dst)
}

// PasswordPolicy 读取当前租户有效的密码策略配置（minLength / requireComplexity / maxAgeDays / historyCount）。
func (s *Service) PasswordPolicy(ctx context.Context) security.PasswordPolicy {
	return security.PasswordPolicy{
		MinLength:         s.Int(ctx, "security.password.minLength", 6),
		RequireComplexity: s.Bool(ctx, "security.password.requireComplexity", false),
		MaxAgeDays:        s.Int(ctx, "security.password.maxAgeDays", 0),
		HistoryCount:      s.Int(ctx, "security.password.historyCount", 0),
	}
}

// PublicParams 返回指定租户下所有 public_visible=true 的有效公开参数（非 nil map）。
func (s *Service) PublicParams(ctx context.Context, tid types.ID) map[string]string {
	if tid == 0 {
		tid = s.tenants.DefaultID()
	}
	gv, tv := s.versions(ctx, tid)
	ck := fmt.Sprintf("cfgpub:%s:%s:%s", gv, tv, tid)
	if raw, ok, _ := s.cache.Get(ctx, ck); ok {
		var out map[string]string
		if json.Unmarshal([]byte(raw), &out) == nil && out != nil {
			return out
		}
	}

	out := map[string]string{}
	if !db.Ready() {
		return out
	}
	var rows []model.SysConfig
	if err := db.From(ctx).Where("public_visible = ?", true).Find(&rows).Error; err != nil {
		return out
	}
	overridableKeys := make([]string, 0, len(rows))
	for _, r := range rows {
		out[r.ConfigKey] = r.ValueString()
		if r.Overridable {
			overridableKeys = append(overridableKeys, r.ConfigKey)
		}
	}
	if len(overridableKeys) > 0 && s.tenants.Enabled() && !s.tenants.IsPlatform(tid) {
		var ovs []model.TenantConfig
		tctx := ctxkit.WithTenant(ctx, tid)
		if err := db.From(tctx).Where("config_key IN ?", overridableKeys).Find(&ovs).Error; err != nil {
			// 数据库瞬态错误不写入缓存
			return out
		}
		for _, ov := range ovs {
			out[ov.ConfigKey] = ov.ValueString()
		}
	}
	if b, err := json.Marshal(out); err == nil {
		_ = s.cache.Set(ctx, ck, string(b), publicCacheTTL)
	}
	return out
}
