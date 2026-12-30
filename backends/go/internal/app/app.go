package app

import (
	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
	"rbac/server/internal/pkg/captcha"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/service/apilog"
	"rbac/server/internal/service/configsvc"
	"rbac/server/internal/service/featuresvc"
	"rbac/server/internal/service/perm"
	"rbac/server/internal/service/session"
	"rbac/server/internal/service/sse"
	"rbac/server/internal/service/tenantsvc"
)

// App 应用级依赖容器，由 main 组装后传给路由与各模块。
type App struct {
	Cfg      *config.Config
	Cache    cache.Cache
	JWT      *security.JWT
	Captcha  captcha.Provider
	Features *featuresvc.Service
	Tenants  *tenantsvc.Service
	Configs  *configsvc.Service
	Perm     *perm.Service
	Session  *session.Service
	SSE      *sse.Hub
	APILogs  *apilog.Writer
	OperLogs *apilog.OperWriter
}

// New 组装依赖（数据库需已通过 db.Open 初始化）。
func New(cfg *config.Config, c cache.Cache) *App {
	j := security.NewJWT(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL)
	var capProvider captcha.Provider = captcha.NewImageProvider(c)
	if cfg.Security.TurnstileSecret != "" {
		capProvider = captcha.NewTurnstileProvider(cfg.Security.TurnstileSecret)
	}
	features := featuresvc.New(cfg)
	tenants := tenantsvc.New(cfg.Tenant, c)
	configs := configsvc.New(c, tenants)
	return &App{
		Cfg:      cfg,
		Cache:    c,
		JWT:      j,
		Captcha:  capProvider,
		Features: features,
		Tenants:  tenants,
		Configs:  configs,
		Perm:     perm.New(c, tenants, features),
		Session:  session.New(c, j, cfg.JWT.RefreshTTL),
		SSE:      sse.NewHub(),
		APILogs:  apilog.NewWriter(1024, 2),
		OperLogs: apilog.NewOperWriter(1024, 2),
	}
}

// Close 优雅释放应用内持有的后台资源（关闭 SSE 订阅、排空异步 API 与操作日志并关闭缓存）。
func (a *App) Close() error {
	if a == nil {
		return nil
	}
	if a.SSE != nil {
		a.SSE.Close()
	}
	if a.APILogs != nil {
		a.APILogs.Close()
	}
	if a.OperLogs != nil {
		a.OperLogs.Close()
	}
	if a.Cache != nil {
		return a.Cache.Close()
	}
	return nil
}
