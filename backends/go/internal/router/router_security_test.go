package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
)

func TestRouterTrustedProxiesAndProdMetricsGating(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Prod without MetricsToken must NOT expose /metrics
	c1 := cache.NewMemory()
	defer c1.Close()
	aProdNoTok := app.New(&config.Config{
		App:           config.AppConfig{Name: "RBAC", Version: "1.0.0", Env: "prod"},
		Tenant:        config.TenantConfig{DefaultTenantID: 1},
		JWT:           config.JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
		Observability: config.ObservabilityConfig{MetricsEnabled: true, MetricsToken: ""},
	}, c1)
	defer aProdNoTok.Close()
	rProdNoTok := New(aProdNoTok)
	w := httptest.NewRecorder()
	rProdNoTok.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("prod /metrics without token = %d, want 404", w.Code)
	}

	// Prod with whitespace-only MetricsToken must ALSO NOT expose /metrics
	c1b := cache.NewMemory()
	defer c1b.Close()
	aProdSpaceTok := app.New(&config.Config{
		App:           config.AppConfig{Name: "RBAC", Version: "1.0.0", Env: "prod"},
		Tenant:        config.TenantConfig{DefaultTenantID: 1},
		JWT:           config.JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
		Observability: config.ObservabilityConfig{MetricsEnabled: true, MetricsToken: "   \t "},
	}, c1b)
	defer aProdSpaceTok.Close()
	rProdSpaceTok := New(aProdSpaceTok)
	wSpace := httptest.NewRecorder()
	rProdSpaceTok.ServeHTTP(wSpace, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if wSpace.Code != http.StatusNotFound {
		t.Fatalf("prod /metrics with whitespace-only token = %d, want 404", wSpace.Code)
	}

	// Prod WITH MetricsToken requires the token
	c2 := cache.NewMemory()
	defer c2.Close()
	aProdTok := app.New(&config.Config{
		App:           config.AppConfig{Name: "RBAC", Version: "1.0.0", Env: "prod"},
		Tenant:        config.TenantConfig{DefaultTenantID: 1},
		JWT:           config.JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
		Observability: config.ObservabilityConfig{MetricsEnabled: true, MetricsToken: "topsecret"},
	}, c2)
	defer aProdTok.Close()
	rProdTok := New(aProdTok)
	w401 := httptest.NewRecorder()
	rProdTok.ServeHTTP(w401, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w401.Code != http.StatusUnauthorized {
		t.Fatalf("prod /metrics missing token = %d, want 401", w401.Code)
	}
	req200 := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req200.Header.Set("X-Metrics-Token", "topsecret")
	w200 := httptest.NewRecorder()
	rProdTok.ServeHTTP(w200, req200)
	if w200.Code != http.StatusOK {
		t.Fatalf("prod /metrics valid token = %d, want 200", w200.Code)
	}

	// Default TrustedProxies=nil must ignore spoofed X-Forwarded-For
	var seenIP string
	rProdTok.GET("/__test_ip", func(c *gin.Context) {
		seenIP = c.ClientIP()
		c.Status(http.StatusOK)
	})
	reqIP := httptest.NewRequest(http.MethodGet, "/__test_ip", nil)
	reqIP.RemoteAddr = "203.0.113.10:54321"
	reqIP.Header.Set("X-Forwarded-For", "1.2.3.4")
	reqIP.Header.Set("X-Real-IP", "5.6.7.8")
	wIP := httptest.NewRecorder()
	rProdTok.ServeHTTP(wIP, reqIP)
	if seenIP != "203.0.113.10" {
		t.Fatalf("spoofed proxy header trusted! ClientIP() = %q, want 203.0.113.10", seenIP)
	}
}
