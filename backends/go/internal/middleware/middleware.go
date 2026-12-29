package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/service/perm"
)

// RequestID 生成或透传 X-Request-ID。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader("X-Request-ID")
		if rid == "" || len(rid) > 64 {
			rid = idgen.Next().String()
		}
		c.Request = c.Request.WithContext(ctxkit.WithRequestID(c.Request.Context(), rid))
		c.Header("X-Request-ID", rid)
		c.Next()
	}
}

// Logger 访问日志。
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("http",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency", time.Since(start).String(),
			"ip", c.ClientIP(),
			"requestId", ctxkit.RequestID(c.Request.Context()),
		)
	}
}

// Recovery 捕获 panic 并返回统一响应体。
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered", "error", r, "path", c.Request.URL.Path)
				resp.Fail(c, errs.ErrInternal)
			}
		}()
		c.Next()
	}
}

// CORS 跨域。origins 包含 "*" 时允许任意来源（不携带 Cookie，鉴权走 Authorization 头）。
func CORS(origins []string) gin.HandlerFunc {
	allowAll := false
	set := map[string]struct{}{}
	for _, o := range origins {
		o = strings.TrimSpace(o)
		if o == "*" {
			allowAll = true
		}
		set[o] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if _, ok := set[origin]; ok || allowAll {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
				c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Request-ID,Accept-Language")
				c.Header("Access-Control-Expose-Headers", "X-Request-ID")
				c.Header("Access-Control-Max-Age", "86400")
			}
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// Feature 功能开关关闭时返回 40400。
func Feature(a *app.App, feature string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !a.Tenants.FeatureEnabled(feature) {
			resp.Fail(c, errs.ErrNotFound)
			return
		}
		c.Next()
	}
}

// Auth 校验访问令牌与会话状态，并把身份写入 context。
func Auth(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		token, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || token == "" {
			resp.Fail(c, errs.ErrUnauthorized)
			return
		}
		claims, err := a.JWT.Parse(token)
		if err != nil {
			if errors.Is(err, security.ErrTokenExpired) {
				resp.Fail(c, errs.ErrTokenExpired)
				return
			}
			resp.Fail(c, errs.ErrUnauthorized)
			return
		}
		ctx := c.Request.Context()
		if a.Session.IsRevoked(ctx, claims.SessionID) {
			resp.Fail(c, errs.ErrSessionInvalid)
			return
		}
		ctx = ctxkit.WithIdentity(ctx, &ctxkit.Identity{
			TenantID:  claims.TenantID,
			UserID:    claims.UserID,
			SessionID: claims.SessionID,
			Username:  claims.Username,
		})
		c.Request = c.Request.WithContext(ctx)
		a.Session.Touch(ctx, claims.SessionID)
		c.Next()
	}
}

// TenantGuard 校验当前租户可用（停用 / 过期返回 40301）。
func TenantGuard(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.Tenants.CheckActive(c.Request.Context(), ctxkit.MustTenantID(c.Request.Context())); err != nil {
			resp.Fail(c, err)
			return
		}
		c.Next()
	}
}

// Permission 加载权限快照并校验接口权限码（code 为空表示仅需登录）。
func Permission(a *app.App, code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		snap, err := a.Perm.Get(ctx, ctxkit.UserID(ctx))
		if err != nil {
			resp.Fail(c, err)
			return
		}
		if !snap.Has(code) {
			resp.Fail(c, errs.ErrForbidden)
			return
		}
		c.Request = c.Request.WithContext(perm.WithSnapshot(ctx, snap))
		c.Next()
	}
}

// AuditMeta 审计所需的路由信息。
type AuditMeta struct {
	OperationID string
	Permission  string
}

const maxAuditBody = 2000

// Audit 记录操作日志（异步写入）。请求体中的密码类字段会被脱敏。
func Audit(meta AuditMeta) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		var body []byte
		if c.Request.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
		}
		c.Next()

		id := ctxkit.IdentityFrom(c.Request.Context())
		if id == nil {
			return
		}
		bizCode := c.GetInt(resp.ContextKeyBizCode)
		log := &model.OperationLog{
			ID:           idgen.Next(),
			UserID:       id.UserID,
			Username:     id.Username,
			Method:       c.Request.Method,
			Path:         c.Request.URL.Path,
			Operation:    meta.OperationID,
			Permission:   meta.Permission,
			StatusCode:   c.Writer.Status(),
			BizCode:      bizCode,
			LatencyMs:    int(time.Since(start).Milliseconds()),
			IP:           c.ClientIP(),
			UserAgent:    truncate(c.Request.UserAgent(), 500),
			ErrorMessage: truncate(c.GetString(resp.ContextKeyErrMsg), 500),
			CreatedAt:    time.Now().UTC(),
		}
		if len(body) > 0 {
			s := truncate(maskSecrets(body), maxAuditBody)
			log.RequestBody = &s
		}
		ctx := ctxkit.WithTenant(context.Background(), id.TenantID)
		go func() {
			if err := db.From(ctx).Create(log).Error; err != nil {
				slog.Warn("write operation log failed", "error", err)
			}
		}()
	}
}

var secretKeys = []string{"password", "oldpassword", "newpassword", "adminpassword", "refreshtoken", "token", "secret"}

func maskSecrets(body []byte) string {
	var v any
	if json.Unmarshal(body, &v) != nil {
		return string(body)
	}
	maskValue(v)
	b, _ := json.Marshal(v)
	return string(b)
}

func maskValue(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			lk := strings.ToLower(k)
			masked := false
			for _, s := range secretKeys {
				if lk == s {
					t[k] = "******"
					masked = true
					break
				}
			}
			if !masked {
				maskValue(val)
			}
		}
	case []any:
		for _, it := range t {
			maskValue(it)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
