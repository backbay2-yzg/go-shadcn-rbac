package app

import (
	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/service/perm"
	"rbac/server/internal/service/session"
	"rbac/server/internal/service/tenantsvc"
)

// App 应用级依赖容器，由 main 组装后传给路由与各模块。
type App struct {
	Cfg     *config.Config
	Cache   cache.Cache
	JWT     *security.JWT
	Tenants *tenantsvc.Service
	Perm    *perm.Service
	Session *session.Service
}

// New 组装依赖（数据库需已通过 db.Open 初始化）。
func New(cfg *config.Config, c cache.Cache) *App {
	j := security.NewJWT(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL)
	tenants := tenantsvc.New(cfg.Tenant, c)
	return &App{
		Cfg:     cfg,
		Cache:   c,
		JWT:     j,
		Tenants: tenants,
		Perm:    perm.New(c, tenants),
		Session: session.New(c, j, cfg.JWT.RefreshTTL),
	}
}
