package featuresvc

import (
	"sort"
	"strings"

	"rbac/server/internal/config"
)

// 内置与可选模块的功能开关常量（对应契约 x-feature 与菜单 sys_permission.feature）。
const (
	FeatureTenant        = "tenant"
	FeatureDevTools      = "devtools"
	FeatureNotice        = "notice"
	FeatureJob           = "job"
	FeatureServerMonitor = "server-monitor"
	FeatureMessage       = "message"
	FeatureNotify        = "notify"
	FeatureSocial        = "social"
	FeatureMFA           = "mfa"
)

// Service 全局功能开关评估服务。
//
// 规则：
//   - 空字符串 "" 表示不依赖任何开关，始终放行；
//   - "tenant" 始终以 tenant.enabled 为唯一事实来源，忽略 features.tenant；
//   - "devtools" 仅在 app.env == "dev" 且显式开启时生效，非 dev 环境强制关闭；
//   - 其余开关读取 config.features，未声明或未知开关默认关闭（fail-closed）。
type Service struct {
	appEnv        string
	tenantEnabled bool
	flags         map[string]bool
}

// New 根据应用配置构建功能开关服务（复制 flags 映射避免外部修改影响运行时）。
func New(cfg *config.Config) *Service {
	if cfg == nil {
		return &Service{flags: map[string]bool{}}
	}
	flags := make(map[string]bool, len(cfg.Features))
	for k, v := range cfg.Features {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" || key == FeatureTenant {
			continue
		}
		flags[key] = v
	}
	return &Service{
		appEnv:        strings.ToLower(strings.TrimSpace(cfg.App.Env)),
		tenantEnabled: cfg.Tenant.Enabled,
		flags:         flags,
	}
}

// Enabled 判断指定功能开关是否开启。空字符串始终返回 true；未知开关默认返回 false。
func (s *Service) Enabled(feature string) bool {
	key := strings.ToLower(strings.TrimSpace(feature))
	switch key {
	case "":
		return true
	case FeatureTenant:
		return s.tenantEnabled
	case FeatureDevTools:
		return s.appEnv == "dev" && s.flags[FeatureDevTools]
	default:
		return s.flags[key]
	}
}

// EnabledList 返回当前所有已开启的功能开关名（按字典序排序，保证非 nil 切片）。
func (s *Service) EnabledList() []string {
	out := make([]string, 0, len(s.flags)+1)
	if s.tenantEnabled {
		out = append(out, FeatureTenant)
	}
	for k, on := range s.flags {
		if !on {
			continue
		}
		if k == FeatureDevTools && s.appEnv != "dev" {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
