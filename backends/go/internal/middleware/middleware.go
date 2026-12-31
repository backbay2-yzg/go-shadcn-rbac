package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/i18n"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/strx"
	"rbac/server/internal/service/perm"
)

func isSafeHeaderID(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

// RequestID 生成或透传合法的 X-Request-ID（仅允许 [A-Za-z0-9._-]，最大 64 字节）。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := strings.TrimSpace(c.GetHeader("X-Request-ID"))
		if !isSafeHeaderID(rid) {
			rid = idgen.Next().String()
		}
		c.Request = c.Request.WithContext(ctxkit.WithRequestID(c.Request.Context(), rid))
		c.Header("X-Request-ID", rid)
		c.Next()
	}
}

// Locale 解析 Accept-Language 并写入 context，同时设置 Content-Language 响应头。
func Locale() gin.HandlerFunc {
	return func(c *gin.Context) {
		loc := i18n.Normalize(c.GetHeader("Accept-Language"))
		c.Request = c.Request.WithContext(ctxkit.WithLocale(c.Request.Context(), loc))
		c.Header("Content-Language", loc)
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
			"traceId", ctxkit.TraceID(c.Request.Context()),
		)
	}
}

// Recovery 捕获 panic 并返回统一响应体；对 http.ErrAbortHandler 依标准库约定重新 panic，已写出响应流时不拼 JSON。
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				if err, ok := r.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(r)
				}
				slog.Error("panic recovered",
					"error", r,
					"path", c.Request.URL.Path,
					"requestId", ctxkit.RequestID(c.Request.Context()),
					"traceId", ctxkit.TraceID(c.Request.Context()),
					"stack", string(debug.Stack()),
				)
				if c.Writer.Written() {
					c.Abort()
					return
				}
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
		if o == "" {
			continue
		}
		if o == "*" {
			allowAll = true
		}
		set[o] = struct{}{}
	}
	return func(c *gin.Context) {
		// 即使允许通配来源，响应仍按请求 Origin 动态回显 ACAO，因此始终输出 Vary: Origin 防缓存污染
		c.Header("Vary", "Origin")
		origin := c.GetHeader("Origin")
		if origin != "" {
			if _, ok := set[origin]; ok || allowAll {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
				c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Request-ID,X-Trace-ID,traceparent,Accept-Language")
				c.Header("Access-Control-Expose-Headers", "X-Request-ID,X-Trace-ID,Content-Disposition,Retry-After")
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

func extractBearerToken(header string) (string, bool) {
	header = strings.TrimSpace(header)
	if len(header) < 7 || !strings.EqualFold(header[:7], "Bearer ") {
		return "", false
	}
	tok := strings.TrimSpace(header[7:])
	return tok, tok != ""
}

// Feature 功能开关关闭时返回 40400。
func Feature(a *app.App, feature string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !a.Features.Enabled(feature) {
			resp.Fail(c, errs.ErrNotFound)
			return
		}
		c.Next()
	}
}

// Auth 校验访问令牌与会话状态，并把身份写入 context。
func Auth(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := extractBearerToken(c.GetHeader("Authorization"))
		if !ok {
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
			TenantID:     claims.TenantID,
			UserID:       claims.UserID,
			SessionID:    claims.SessionID,
			Username:     claims.Username,
			Impersonated: claims.Impersonated,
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

var passwordChangeExemptOps = map[string]bool{
	"getCurrentUser":  true,
	"getCurrentMenus": true,
	"logout":          true,
	"changePassword":  true,
	"verifyPassword":  true,
}

// PasswordGuard 若用户必须修改密码（被重置或密码过期），拒绝白名单以外的受保护接口（40303）。
// 平台管理员模拟租户视角会话（Impersonated）自动放行。
func PasswordGuard(a *app.App, operationID string) gin.HandlerFunc {
	if passwordChangeExemptOps[operationID] {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		if ctxkit.IsImpersonated(ctx) {
			c.Next()
			return
		}
		snap := perm.SnapshotFrom(ctx)
		if snap != nil {
			maxAge := 0
			if a != nil && a.Configs != nil {
				maxAge = a.Configs.Int(ctx, "security.password.maxAgeDays", 0)
			}
			if security.NeedsPasswordChange(snap.MustChangePwd, snap.PwdChangedAt, maxAge, time.Now().UTC()) {
				resp.Fail(c, errs.ErrPasswordChangeRequired)
				return
			}
		}
		c.Next()
	}
}

var mfaSetupExemptOps = map[string]bool{
	"getCurrentUser":  true,
	"getCurrentMenus": true,
	"logout":          true,
	"changePassword":  true,
	"verifyPassword":  true,
	"getMyMFAStatus":  true,
	"setupMyMFA":      true,
	"enableMyMFA":     true,
}

// MFAGuard 若用户持有强制 MFA 的角色且尚未绑定 MFA（且 mfa 功能开关已开启），拒绝白名单以外的受保护接口（40304）。
// 平台管理员模拟租户视角会话（Impersonated）自动放行。
func MFAGuard(a *app.App, operationID string) gin.HandlerFunc {
	if mfaSetupExemptOps[operationID] {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		if ctxkit.IsImpersonated(ctx) {
			c.Next()
			return
		}
		if a != nil && a.Features != nil && a.Features.Enabled("mfa") {
			if snap := perm.SnapshotFrom(ctx); snap != nil && snap.MFASetupRequired(true) {
				resp.Fail(c, errs.ErrMFASetupRequired)
				return
			}
		}
		c.Next()
	}
}

var demoExemptOps = map[string]bool{
	"login":             true,
	"refreshToken":      true,
	"logout":            true,
	"verifyPassword":    true,
	"verifyMFALogin":    true,
	"impersonateTenant": true,
}

// DemoGuard 演示保护模式（app.demoMode=true）：放行只读请求与基础认证/模拟视角切换操作，
// 拦截其余非 GET 写操作并返回 403 / 40305，防止公开演示环境数据被篡改或破坏。
func DemoGuard(a *app.App, method, operationID string) gin.HandlerFunc {
	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions || demoExemptOps[operationID] {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		if a != nil && a.Cfg != nil && a.Cfg.IsDemo() {
			resp.Fail(c, errs.ErrDemoMode)
			return
		}
		c.Next()
	}
}

// AuditMeta 审计所需的路由信息。
type AuditMeta struct {
	OperationID string
	Permission  string
}

const (
	maxAuditBody      = 2000
	auditCaptureLimit = 64 << 10 // 64 KiB 审计预览上限；超过时保留完整请求体给下游，不截断请求体
)

type multiReadCloser struct {
	io.Reader
	io.Closer
}

// Audit 记录操作日志（经 App.OperLogs 有界队列异步写入并支持停机排空）。
// 请求体中的敏感字段会被脱敏，且绝不截断下游读取的大请求体。
func Audit(a *app.App, meta AuditMeta) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		var (
			preview      []byte
			bodyTooLarge bool
		)
		ct := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
		if c.Request.Body != nil && !strings.HasPrefix(ct, "multipart/") {
			origBody := c.Request.Body
			buf, _ := io.ReadAll(io.LimitReader(origBody, auditCaptureLimit+1))
			c.Request.Body = multiReadCloser{
				Reader: io.MultiReader(bytes.NewReader(buf), origBody),
				Closer: origBody,
			}
			if len(buf) > auditCaptureLimit {
				bodyTooLarge = true
			} else {
				preview = buf
			}
		}
		c.Next()

		id := ctxkit.IdentityFrom(c.Request.Context())
		if id == nil {
			return
		}
		bizCode := c.GetInt(resp.ContextKeyBizCode)
		log := &model.OperationLog{
			UserID:       id.UserID,
			Username:     id.Username,
			Method:       strx.TruncateUTF8(c.Request.Method, 10),
			Path:         strx.TruncateUTF8(c.Request.URL.Path, 255),
			Operation:    meta.OperationID,
			Permission:   meta.Permission,
			StatusCode:   c.Writer.Status(),
			BizCode:      bizCode,
			LatencyMs:    int(time.Since(start).Milliseconds()),
			IP:           c.ClientIP(),
			UserAgent:    strx.TruncateUTF8(c.Request.UserAgent(), 500),
			ErrorMessage: strx.TruncateUTF8(c.GetString(resp.ContextKeyErrMsg), 500),
			CreatedAt:    time.Now().UTC(),
		}
		if bodyTooLarge {
			s := "[body omitted: exceeds audit capture limit]"
			log.RequestBody = &s
		} else if len(preview) > 0 {
			s := strx.TruncateUTF8(maskSecretsForOp(preview, meta.OperationID), maxAuditBody)
			log.RequestBody = &s
		}
		if a != nil && a.OperLogs != nil {
			if !a.OperLogs.Enqueue(id.TenantID, log) {
				slog.Warn("operation log dropped", "operation", meta.OperationID, "dropped", a.OperLogs.Dropped())
			}
			return
		}
		if !db.Ready() {
			return
		}
		ctx := ctxkit.WithTenant(context.Background(), id.TenantID)
		if err := db.From(ctx).Create(log).Error; err != nil {
			slog.Warn("write operation log failed", "error", err)
		}
	}
}

var secretSubstrings = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"apikey",
	"api_key",
	"privatekey",
	"private_key",
	"recoverycode",
	"recovery_code",
	"verifycode",
	"verify_code",
	"credential",
}

var codeSensitiveOps = map[string]bool{
	"enableMyMFA":    true,
	"disableMyMFA":   true,
	"verifyMFALogin": true,
	"register":       true,
	"resetPassword":  true,
	"bindMySocial":   true,
}

func isSensitiveKey(k string, maskCode bool) bool {
	lk := strings.ToLower(k)
	if maskCode && lk == "code" {
		return true
	}
	for _, sub := range secretSubstrings {
		if strings.Contains(lk, sub) {
			return true
		}
	}
	return false
}

func maskSecrets(body []byte) string {
	return maskSecretsForOp(body, "")
}

func maskSecretsForOp(body []byte, operationID string) string {
	var v any
	if json.Unmarshal(body, &v) != nil {
		// 非 JSON 或格式异常请求体不原样落库，防止未脱敏凭据泄露
		return "[non-json body omitted]"
	}
	maskValue(v, codeSensitiveOps[operationID])
	b, _ := json.Marshal(v)
	return string(b)
}

func maskValue(v any, maskCode bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSensitiveKey(k, maskCode) {
				t[k] = "******"
				continue
			}
			maskValue(val, maskCode)
		}
	case []any:
		for _, it := range t {
			maskValue(it, maskCode)
		}
	}
}
