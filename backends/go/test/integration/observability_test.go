package integration

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"rbac/server/internal/config"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
)

func TestAPILogsAndObservability(t *testing.T) {
	freshDB(t)

	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Observability.MetricsEnabled = true
	})

	// 1. 验证 W3C traceparent 透传为 X-Trace-ID 响应头
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/health", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("X-Trace-ID"); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("expected traceparent traceId echoed in X-Trace-ID, got %q", got)
	}

	// 2. 验证 Prometheus /metrics 输出标准文本指标
	mResp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	mBody, _ := io.ReadAll(mResp.Body)
	mResp.Body.Close()
	if mResp.StatusCode != 200 || !strings.Contains(string(mBody), "rbac_http_requests_total") || !strings.Contains(string(mBody), "rbac_go_goroutines") {
		t.Fatalf("unexpected /metrics output: status=%d body=%s", mResp.StatusCode, string(mBody))
	}

	// 3. 开启 audit.apiLog.enabled 并验证 GET 请求与 traceId 异步落库 sys_api_log
	vTrue := "true"
	if err := db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "audit.apiLog.enabled").Update("config_value", &vTrue).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		vFalse := "false"
		_ = db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "audit.apiLog.enabled").Update("config_value", &vFalse).Error
	})
	srv2 := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
	})
	admin := newClient(t, srv2)
	admin.login("", "admin", "admin123")

	// 调用工作台真实统计（GET 请求）
	var dash struct {
		UserCount   int `json:"userCount"`
		RoleCount   int `json:"roleCount"`
		OnlineCount int `json:"onlineCount"`
		LoginTrend  []struct {
			Date    string `json:"date"`
			Success int    `json:"success"`
		} `json:"loginTrend"`
	}
	admin.ok("GET", "/dashboard/stats", nil, &dash)
	if dash.UserCount < 1 || dash.RoleCount < 1 || len(dash.LoginTrend) != 7 {
		t.Fatalf("unexpected dashboard stats: %+v", dash)
	}

	// 轮询查询异步落库的 API 访问日志，确认 GET /dashboard/stats 已记录并带 traceId
	pollUntil(t, 3*time.Second, func() bool {
		var apiLogs struct {
			Items []struct {
				Method  string `json:"method"`
				Path    string `json:"path"`
				TraceID string `json:"traceId"`
			} `json:"items"`
			Total int `json:"total"`
		}
		admin.ok("GET", "/monitor/api-logs?method=GET", nil, &apiLogs)
		for _, item := range apiLogs.Items {
			if strings.HasSuffix(item.Path, "/dashboard/stats") && item.TraceID != "" {
				return true
			}
		}
		return false
	})
}
