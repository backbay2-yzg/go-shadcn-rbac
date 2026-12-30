package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"

	"rbac/server/internal/app"
	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
)

// unsupportedFeatures 声明本后端未实现的可选功能模块（仅允许跳过契约中带 x-feature 的接口）。
// Go 参考后端默认实现全部契约接口，此列表为空；派生裁剪后端或其他语言后端可按需声明未实现模块，
// 其对应路径在运行时须由 NoRoute 统一返回 HTTP 404 / code 40400（与功能开关关闭时行为一致）。
var unsupportedFeatures = []string{}

// TestRoutesMatchContract 校验路由表与 contracts/openapi.yaml 完全一致：
// 方法 + 路径、operationId、x-permission、公开接口（security: []）、x-feature、x-audit。
func TestRoutesMatchContract(t *testing.T) {
	spec := loadSpec(t)
	for _, msg := range checkContractParity(spec, Routes(nil), unsupportedFeatures) {
		t.Error(msg)
	}
}

func checkContractParity(spec *openAPISpec, routes []Route, unsupported []string) []string {
	var errs []string

	unsupportedSet := make(map[string]bool, len(unsupported))
	for _, f := range unsupported {
		key := strings.ToLower(strings.TrimSpace(f))
		if key == "" {
			errs = append(errs, "unsupportedFeatures must not contain empty feature name (core operations cannot be skipped)")
			continue
		}
		unsupportedSet[key] = true
	}

	type op struct {
		OperationID string
		Perm        string
		HasPerm     bool
		Public      bool
		Feature     string
		NoAudit     bool
	}
	contract := map[string]op{}
	for path, item := range spec.Paths {
		for method, raw := range item {
			m := strings.ToUpper(method)
			if m != "GET" && m != "POST" && m != "PUT" && m != "DELETE" && m != "PATCH" {
				continue
			}
			var o struct {
				OperationID string            `yaml:"operationId"`
				Permission  *string           `yaml:"x-permission"`
				Feature     string            `yaml:"x-feature"`
				Audit       *bool             `yaml:"x-audit"`
				Security    *[]map[string]any `yaml:"security"`
			}
			if err := raw.Decode(&o); err != nil {
				errs = append(errs, fmt.Sprintf("decode %s %s: %v", m, path, err))
				continue
			}
			c := op{OperationID: o.OperationID, Feature: o.Feature}
			if o.Permission != nil {
				c.Perm, c.HasPerm = *o.Permission, true
			}
			c.Public = o.Security != nil && len(*o.Security) == 0
			c.NoAudit = o.Audit != nil && !*o.Audit
			contract[m+" "+path] = c

			if !c.Public && !c.HasPerm {
				errs = append(errs, fmt.Sprintf("contract %s %s: protected operation must declare x-permission (use '' for login-only)", m, path))
			}
		}
	}

	paramRe := regexp.MustCompile(`:([A-Za-z0-9_]+)`)
	seen := map[string]bool{}
	for _, r := range routes {
		key := r.Method + " " + paramRe.ReplaceAllString(r.Path, "{$1}")
		seen[key] = true
		c, ok := contract[key]
		if !ok {
			errs = append(errs, fmt.Sprintf("route %s is not defined in contract", key))
			continue
		}
		if feat := strings.ToLower(strings.TrimSpace(c.Feature)); feat != "" && unsupportedSet[feat] {
			errs = append(errs, fmt.Sprintf("route %s implements feature %q which is listed in unsupportedFeatures", key, c.Feature))
			continue
		}
		if c.OperationID != r.OperationID {
			errs = append(errs, fmt.Sprintf("%s: operationId contract=%q route=%q", key, c.OperationID, r.OperationID))
		}
		if c.Public != r.Public {
			errs = append(errs, fmt.Sprintf("%s: public contract=%v route=%v", key, c.Public, r.Public))
		}
		if !r.Public && c.Perm != r.Perm {
			errs = append(errs, fmt.Sprintf("%s: permission contract=%q route=%q", key, c.Perm, r.Perm))
		}
		if c.Feature != r.Feature {
			errs = append(errs, fmt.Sprintf("%s: feature contract=%q route=%q", key, c.Feature, r.Feature))
		}
		if r.Method != "GET" && c.NoAudit != r.NoAudit {
			errs = append(errs, fmt.Sprintf("%s: noAudit contract=%v route=%v", key, c.NoAudit, r.NoAudit))
		}
	}
	var missing []string
	for key, c := range contract {
		if seen[key] {
			continue
		}
		if feat := strings.ToLower(strings.TrimSpace(c.Feature)); feat != "" && unsupportedSet[feat] {
			continue
		}
		missing = append(missing, key)
	}
	sort.Strings(missing)
	for _, key := range missing {
		errs = append(errs, fmt.Sprintf("contract operation %s has no route", key))
	}
	return errs
}

func TestContractParityUnsupportedFeatures(t *testing.T) {
	const sampleYAML = `
paths:
  /health:
    get:
      operationId: health
      security: []
  /monitor/jobs:
    get:
      operationId: listJobs
      x-permission: monitor:job:list
      x-feature: job
`
	var spec openAPISpec
	if err := yaml.Unmarshal([]byte(sampleYAML), &spec); err != nil {
		t.Fatalf("unmarshal sample spec: %v", err)
	}

	coreOnly := []Route{
		{Method: http.MethodGet, Path: "/health", OperationID: "health", Public: true},
	}
	withJob := []Route{
		{Method: http.MethodGet, Path: "/health", OperationID: "health", Public: true},
		{Method: http.MethodGet, Path: "/monitor/jobs", OperationID: "listJobs", Perm: "monitor:job:list", Feature: "job"},
	}

	if errs := checkContractParity(&spec, coreOnly, nil); len(errs) != 1 || !strings.Contains(errs[0], "GET /monitor/jobs") {
		t.Fatalf("expected missing job route error, got: %v", errs)
	}
	if errs := checkContractParity(&spec, coreOnly, []string{"job"}); len(errs) != 0 {
		t.Fatalf("expected unsupportedFeatures=[job] to pass, got: %v", errs)
	}
	if errs := checkContractParity(&spec, nil, []string{"job"}); len(errs) != 1 || !strings.Contains(errs[0], "GET /health") {
		t.Fatalf("core operation without x-feature must not be skipped, got: %v", errs)
	}
	if errs := checkContractParity(&spec, coreOnly, []string{""}); len(errs) == 0 {
		t.Fatal("empty feature in unsupportedFeatures must be rejected")
	}
	if errs := checkContractParity(&spec, withJob, []string{"job"}); len(errs) != 1 || !strings.Contains(errs[0], "unsupportedFeatures") {
		t.Fatalf("route registered for unsupported feature must be rejected, got: %v", errs)
	}
}

func TestUnregisteredOptionalRouteReturns40400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		App:    config.AppConfig{Name: "RBAC Admin", Version: "1.0.0", Env: "dev"},
		Tenant: config.TenantConfig{Enabled: false, DefaultTenantID: 1},
		JWT:    config.JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
	}
	engine := New(app.New(cfg, cache.NewMemory()))

	// 1. 未注册的可选模块路由（相当于 unsupportedFeatures 跳过注册）-> 404 / 40400
	// 2. 已注册但功能开关关闭的路由（/tenant/tenants）-> 404 / 40400
	for _, path := range []string{BasePath + "/monitor/jobs", BasePath + "/tenant/tenants"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		engine.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("%s: http status = %d, want 404", path, w.Code)
		}
		var env struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatalf("%s: invalid json %q: %v", path, w.Body.String(), err)
		}
		if env.Code != 40400 {
			t.Fatalf("%s: biz code = %d, want 40400", path, env.Code)
		}
	}
}

type openAPISpec struct {
	Paths map[string]map[string]yaml.Node `yaml:"paths"`
}

func loadSpec(t *testing.T) *openAPISpec {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "contracts", "openapi.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read contract: %v", err)
	}
	var s openAPISpec
	if err := yaml.Unmarshal(data, &s); err != nil {
		t.Fatalf("parse contract: %v", err)
	}
	return &s
}
