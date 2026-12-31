package monitor

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
)

var (
	processStartedAt = time.Now().UTC()
	// 禁止通过运维缓存接口手动删除的安全与版本控制关键前缀（防止解除会话吊销、绕过失败锁定、复活权限缓存或破坏分布式锁）
	protectedCacheKeyPrefixes = []string{
		"sess:revoked:",
		"login:fail:",
		"verifypwd:fail:",
		"rl:",
		"auth:vcode:",
		"mfa:",
		"permver:",
		"cfgver:",
		"tenantver:",
		"job:",
		"file:ticket:",
		"oauth:state:",
		"captcha:",
	}
	// 列表查询中必须屏蔽的能力令牌/验证态前缀（禁止任何运维角色浏览）
	redactedCacheKeyPrefixes = []string{
		"file:ticket:",
		"mfa:",
		"oauth:state:",
		"captcha:",
		"auth:vcode:",
	}
)

type CacheKeysQuery struct {
	Prefix string `form:"prefix" binding:"max=128"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=200"`
}

type CacheKeyDeleteQuery struct {
	Key string `form:"key" binding:"required,max=256"`
}

func isRedactedCacheKey(key string) bool {
	for _, p := range redactedCacheKeyPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

type ServerStatsDTO struct {
	Hostname        string    `json:"hostname"`
	OS              string    `json:"os"`
	Arch            string    `json:"arch"`
	NumCPU          int       `json:"numCpu"`
	GoVersion       string    `json:"goVersion"`
	PID             int       `json:"pid"`
	StartedAt       time.Time `json:"startedAt"`
	UptimeSec       int64     `json:"uptimeSec"`
	Goroutines      int       `json:"goroutines"`
	AllocBytes      uint64    `json:"allocBytes"`
	TotalAllocBytes uint64    `json:"totalAllocBytes"`
	SysBytes        uint64    `json:"sysBytes"`
	HeapInuseBytes  uint64    `json:"heapInuseBytes"`
	NumGC           uint32    `json:"numGC"`
	DBDriver        string    `json:"dbDriver"`
	DBOpenConns     int       `json:"dbOpenConns"`
	DBInUse         int       `json:"dbInUse"`
	DBIdle          int       `json:"dbIdle"`
	DBMaxOpenConns  int       `json:"dbMaxOpenConns"`
	DBWaitCount     int64     `json:"dbWaitCount"`
}

func (s *Service) isPlatform(ctx context.Context) bool {
	return s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx))
}

func (s *Service) ServerStats(ctx context.Context) (*ServerStatsDTO, error) {
	if !s.isPlatform(ctx) {
		return nil, errs.ErrForbidden
	}
	host, _ := os.Hostname()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	dto := &ServerStatsDTO{
		Hostname:        host,
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		NumCPU:          runtime.NumCPU(),
		GoVersion:       runtime.Version(),
		PID:             os.Getpid(),
		StartedAt:       processStartedAt,
		UptimeSec:       int64(time.Since(processStartedAt).Seconds()),
		Goroutines:      runtime.NumGoroutine(),
		AllocBytes:      m.Alloc,
		TotalAllocBytes: m.TotalAlloc,
		SysBytes:        m.Sys,
		HeapInuseBytes:  m.HeapInuse,
		NumGC:           m.NumGC,
		DBDriver:        s.app.Cfg.Database.Driver,
	}
	if db.Ready() {
		if sqlDB, err := db.Raw().DB(); err == nil {
			st := sqlDB.Stats()
			dto.DBOpenConns = st.OpenConnections
			dto.DBInUse = st.InUse
			dto.DBIdle = st.Idle
			dto.DBMaxOpenConns = st.MaxOpenConnections
			dto.DBWaitCount = st.WaitCount
		}
	}
	return dto, nil
}

func (s *Service) CacheStats(ctx context.Context) (*cache.Stats, error) {
	if !s.isPlatform(ctx) {
		return nil, errs.ErrForbidden
	}
	st := s.app.Cache.Stats(ctx)
	return &st, nil
}

func (s *Service) ListCacheKeys(ctx context.Context, prefix string, limit int) ([]cache.KeyMeta, error) {
	if !s.isPlatform(ctx) {
		return nil, errs.ErrForbidden
	}
	if limit <= 0 {
		limit = 100
	} else if limit > 200 {
		limit = 200
	}
	items, err := s.app.Cache.Keys(ctx, strings.TrimSpace(prefix), limit)
	if err != nil {
		return nil, err
	}
	out := make([]cache.KeyMeta, 0, len(items))
	for _, it := range items {
		if isRedactedCacheKey(it.Key) {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

func (s *Service) DeleteCacheKey(ctx context.Context, key string) error {
	if !s.isPlatform(ctx) {
		return errs.ErrForbidden
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return errs.Validation(errs.FieldError{Field: "key", Message: "不能为空"})
	}
	for _, p := range protectedCacheKeyPrefixes {
		if strings.HasPrefix(key, p) {
			return errs.Biz("安全敏感缓存键不允许手动删除")
		}
	}
	return s.app.Cache.Del(ctx, key)
}

func (h *Handler) ServerStats(c *gin.Context) {
	dto, err := h.svc.ServerStats(c.Request.Context())
	httpx.Data(c, dto, err)
}

func (h *Handler) CacheStats(c *gin.Context) {
	dto, err := h.svc.CacheStats(c.Request.Context())
	httpx.Data(c, dto, err)
}

func (h *Handler) ListCacheKeys(c *gin.Context) {
	q, ok := httpx.Query[CacheKeysQuery](c)
	if !ok {
		return
	}
	items, err := h.svc.ListCacheKeys(c.Request.Context(), q.Prefix, q.Limit)
	httpx.Data(c, items, err)
}

func (h *Handler) DeleteCacheKey(c *gin.Context) {
	q, ok := httpx.Query[CacheKeyDeleteQuery](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DeleteCacheKey(c.Request.Context(), q.Key))
}
