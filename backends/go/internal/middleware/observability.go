package middleware

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"runtime"
	rtmetrics "runtime/metrics"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/strx"
	"rbac/server/internal/pkg/types"
)

// Trace 解析或生成符合 W3C Trace Context 规范的 traceparent / X-Trace-ID，写入 context 并透传响应头。
func Trace() gin.HandlerFunc {
	return func(c *gin.Context) {
		traceID := parseTraceID(c.GetHeader("traceparent"), c.GetHeader("X-Trace-ID"))
		c.Request = c.Request.WithContext(ctxkit.WithTraceID(c.Request.Context(), traceID))
		c.Header("X-Trace-ID", traceID)
		c.Next()
	}
}

func parseTraceID(traceparent, xTrace string) string {
	// W3C traceparent: <version:2hex(!=ff)>-<trace-id:32hex(!=0)>-<parent-id:16hex(!=0)>-<flags:2hex>
	if tp := strings.TrimSpace(traceparent); tp != "" {
		parts := strings.Split(tp, "-")
		if len(parts) == 4 &&
			len(parts[0]) == 2 && isHex(parts[0]) && !strings.EqualFold(parts[0], "ff") &&
			len(parts[1]) == 32 && isHex(parts[1]) && !isAllZero(parts[1]) &&
			len(parts[2]) == 16 && isHex(parts[2]) && !isAllZero(parts[2]) &&
			len(parts[3]) == 2 && isHex(parts[3]) {
			return strings.ToLower(parts[1])
		}
	}
	if xt := strings.TrimSpace(xTrace); isSafeHeaderID(xt) {
		return xt
	}
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func isAllZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

// ---------------- Zero-dep Prometheus Metrics ----------------

type metricKey struct {
	method string
	path   string
	status int
}

type metricSample struct {
	key    metricKey
	count  uint64
	durSum float64
}

type metricsRegistry struct {
	mu      sync.RWMutex
	counts  map[metricKey]uint64
	durSums map[metricKey]float64
}

var httpMetrics = &metricsRegistry{
	counts:  make(map[metricKey]uint64),
	durSums: make(map[metricKey]float64),
}

func normalizeMetricMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodHead, http.MethodOptions:
		return m
	default:
		return "OTHER"
	}
}

// Metrics 记录 HTTP 请求计数与延迟累计（低基数：标准方法白名单 + Gin FullPath 模板）。
func Metrics() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		k := metricKey{method: normalizeMetricMethod(c.Request.Method), path: route, status: c.Writer.Status()}
		secs := time.Since(start).Seconds()
		httpMetrics.mu.Lock()
		httpMetrics.counts[k]++
		httpMetrics.durSums[k] += secs
		httpMetrics.mu.Unlock()
	}
}

// MetricsHandler 输出标准 Prometheus text exposition 格式（无令牌校验，兼容已有调用）。
func MetricsHandler() gin.HandlerFunc {
	return MetricsHandlerWithToken("")
}

func heapAllocBytes() uint64 {
	samples := []rtmetrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	rtmetrics.Read(samples)
	if samples[0].Value.Kind() == rtmetrics.KindUint64 {
		return samples[0].Value.Uint64()
	}
	return 0
}

// MetricsHandlerWithToken 输出 Prometheus text exposition 格式；
// 当 token 非空时要求通过 Authorization: Bearer <token> 或 X-Metrics-Token 校验（SHA-256 常量时间比较）。
func MetricsHandlerWithToken(token string) gin.HandlerFunc {
	trimmed := strings.TrimSpace(token)
	hasToken := trimmed != ""
	expectedHash := sha256.Sum256([]byte(trimmed))
	return func(c *gin.Context) {
		if hasToken {
			got := strings.TrimSpace(c.GetHeader("X-Metrics-Token"))
			if got == "" {
				if bearer, ok := extractBearerToken(c.GetHeader("Authorization")); ok {
					got = bearer
				}
			}
			gotHash := sha256.Sum256([]byte(got))
			if subtle.ConstantTimeCompare(gotHash[:], expectedHash[:]) != 1 {
				resp.Fail(c, errs.ErrUnauthorized)
				return
			}
		}

		// 短暂持有读锁快照指标；使用无 STW 的 runtime/metrics 采样堆内存
		httpMetrics.mu.RLock()
		samples := make([]metricSample, 0, len(httpMetrics.counts))
		for k, cnt := range httpMetrics.counts {
			samples = append(samples, metricSample{
				key:    k,
				count:  cnt,
				durSum: httpMetrics.durSums[k],
			})
		}
		httpMetrics.mu.RUnlock()

		memAlloc := heapAllocBytes()

		sort.Slice(samples, func(i, j int) bool {
			if samples[i].key.path != samples[j].key.path {
				return samples[i].key.path < samples[j].key.path
			}
			if samples[i].key.method != samples[j].key.method {
				return samples[i].key.method < samples[j].key.method
			}
			return samples[i].key.status < samples[j].key.status
		})

		var sb strings.Builder
		sb.WriteString("# HELP rbac_http_requests_total Total HTTP requests handled.\n")
		sb.WriteString("# TYPE rbac_http_requests_total counter\n")
		for _, s := range samples {
			fmt.Fprintf(&sb, "rbac_http_requests_total{method=%q,path=%q,status=\"%d\"} %d\n",
				s.key.method, s.key.path, s.key.status, s.count)
		}
		sb.WriteString("# HELP rbac_http_request_duration_seconds_sum Cumulative HTTP request duration in seconds.\n")
		sb.WriteString("# TYPE rbac_http_request_duration_seconds_sum counter\n")
		for _, s := range samples {
			fmt.Fprintf(&sb, "rbac_http_request_duration_seconds_sum{method=%q,path=%q,status=\"%d\"} %.6f\n",
				s.key.method, s.key.path, s.key.status, s.durSum)
		}
		sb.WriteString("# HELP rbac_go_goroutines Current number of goroutines.\n")
		sb.WriteString("# TYPE rbac_go_goroutines gauge\n")
		fmt.Fprintf(&sb, "rbac_go_goroutines %d\n", runtime.NumGoroutine())
		sb.WriteString("# HELP rbac_go_mem_alloc_bytes Bytes of allocated heap objects.\n")
		sb.WriteString("# TYPE rbac_go_mem_alloc_bytes gauge\n")
		fmt.Fprintf(&sb, "rbac_go_mem_alloc_bytes %d\n", memAlloc)

		c.Data(http.StatusOK, "text/plain; version=0.0.4; charset=utf-8", []byte(sb.String()))
	}
}

// APIAccessLog 可选异步记录全量 API（含 GET）访问耗时与 TraceID（由 sys_config audit.apiLog.enabled 控制）。
func APIAccessLog(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if a == nil || a.Configs == nil || a.Tenants == nil {
			return
		}
		path := c.Request.URL.Path
		if path == "/api/v1/health" || strings.HasPrefix(path, "/api/v1/monitor/api-logs") || strings.HasPrefix(path, "/api/v1/message/stream") {
			return
		}
		reqCtx := c.Request.Context()
		tid := ctxkit.MustTenantID(reqCtx)
		if tid == 0 {
			tid = a.Tenants.DefaultID()
		}
		cfgCtx := ctxkit.WithTenant(context.Background(), tid)
		if !a.Configs.Bool(cfgCtx, "audit.apiLog.enabled", false) {
			return
		}
		var uid types.ID
		var uname string
		if id := ctxkit.IdentityFrom(reqCtx); id != nil {
			uid = id.UserID
			uname = id.Username
		}
		status := c.Writer.Status()
		errMsg := c.GetString(resp.ContextKeyErrMsg)
		if errMsg == "" && status < http.StatusInternalServerError && len(c.Errors) > 0 {
			errMsg = c.Errors.String()
		}
		rec := &model.APIAccessLog{
			ID:           idgen.Next(),
			UserID:       uid,
			Username:     uname,
			Method:       strx.TruncateUTF8(c.Request.Method, 10),
			Path:         strx.TruncateUTF8(path, 255),
			StatusCode:   status,
			LatencyMs:    int(time.Since(start).Milliseconds()),
			IP:           c.ClientIP(),
			UserAgent:    strx.TruncateUTF8(c.Request.UserAgent(), 512),
			RequestID:    ctxkit.RequestID(reqCtx),
			TraceID:      ctxkit.TraceID(reqCtx),
			ErrorMessage: strx.TruncateUTF8(errMsg, 500),
			CreatedAt:    time.Now().UTC(),
		}
		if a.APILogs != nil {
			a.APILogs.Enqueue(tid, rec)
			return
		}
		if db.Ready() {
			bgCtx := ctxkit.WithTenant(context.Background(), tid)
			_ = db.From(bgCtx).Create(rec).Error
		}
	}
}
