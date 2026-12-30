// Package integration 端到端接口测试：启动真实 HTTP 服务 + 真实数据库，按契约调用接口。
//
// 运行方式（任选其一）：
//
//	# 使用内嵌 PostgreSQL（首次运行会下载 PostgreSQL 二进制）
//	RBAC_TEST_EMBEDDED_PG=1 go test ./test/integration/ -v
//
//	# 使用已有数据库（必须是专用的空测试库，测试会回滚并重建全部表）
//	RBAC_TEST_DRIVER=mysql RBAC_TEST_DSN="root:pwd@tcp(127.0.0.1:3306)/rbac_test?charset=utf8mb4&parseTime=true&loc=UTC" go test ./test/integration/ -v
//
// 未设置以上环境变量时跳过。
package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/golang-migrate/migrate/v4"

	"rbac/server/internal/app"
	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/pkg/validate"
	"rbac/server/internal/router"
)

var baseCfg *config.Config

func TestMain(m *testing.M) {
	driver, dsn := os.Getenv("RBAC_TEST_DRIVER"), os.Getenv("RBAC_TEST_DSN")
	var stop func()
	if dsn == "" {
		if os.Getenv("RBAC_TEST_EMBEDDED_PG") != "1" {
			fmt.Println("skip integration tests: set RBAC_TEST_EMBEDDED_PG=1 or RBAC_TEST_DRIVER/RBAC_TEST_DSN")
			os.Exit(0)
		}
		pgCfg := embeddedpostgres.DefaultConfig().
			Port(54329).Database("rbac_test").Username("postgres").Password("postgres").
			RuntimePath(filepath.Join(os.TempDir(), "rbac-embedded-pg")).
			StartTimeout(60 * time.Second).Logger(io.Discard)
		if repo := os.Getenv("RBAC_TEST_PG_REPO"); repo != "" {
			// 例如 https://maven.aliyun.com/repository/public（Maven Central 不可达时使用镜像）
			pgCfg = pgCfg.BinaryRepositoryURL(repo)
		}
		pg := embeddedpostgres.NewDatabase(pgCfg)
		if err := pg.Start(); err != nil {
			fmt.Println("start embedded postgres:", err)
			os.Exit(1)
		}
		stop = func() { _ = pg.Stop() }
		driver = "postgres"
		dsn = "host=127.0.0.1 port=54329 user=postgres password=postgres dbname=rbac_test sslmode=disable TimeZone=UTC"
	}
	if driver == "" {
		driver = "postgres"
	}

	cfg := mustCfg(driver, dsn)
	baseCfg = cfg

	if err := resetDB(cfg.Database); err != nil {
		fmt.Println("reset database:", err)
		if stop != nil {
			stop()
		}
		os.Exit(1)
	}
	if _, err := db.Open(cfg.Database); err != nil {
		fmt.Println("open database:", err)
		os.Exit(1)
	}
	validate.Setup()
	validate.RegisterCustom()
	if os.Getenv("RBAC_TEST_VERBOSE") != "1" {
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	}

	code := m.Run()
	_ = db.Close()
	if stop != nil {
		stop()
	}
	os.Exit(code)
}

func mustCfg(driver, dsn string) *config.Config {
	os.Setenv("APP_DATABASE_DRIVER", driver)
	os.Setenv("APP_DATABASE_DSN", dsn)
	os.Setenv("APP_JWT_SECRET", "integration-test-secret-0123456789abcdef")
	os.Setenv("APP_DATABASE_MIGRATIONS_DIR", filepath.Join("..", "..", "..", "..", "db", "migrations"))
	cfg, err := config.Load("")
	if err != nil {
		panic(err)
	}
	cfg.Database.LogLevel = "silent"
	cfg.Log.Level = "error"
	return cfg
}

// resetDB 回滚全部迁移后重新执行，保证从干净的种子数据开始。
func resetDB(c config.DatabaseConfig) error {
	m, closeFn, err := db.NewMigrator(c)
	if err != nil {
		return err
	}
	defer closeFn()
	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("down: %w", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("up: %w", err)
	}
	return nil
}

// freshDB 在顶层测试开始时重置数据库到干净的初始种子状态，消除测试间状态污染与顺序依赖。
func freshDB(t *testing.T) {
	t.Helper()
	if err := resetDB(baseCfg.Database); err != nil {
		t.Fatalf("freshDB: %v", err)
	}
}

// pollUntil 轮询直到条件满足或超时，替代脆弱的固定 time.Sleep。
func pollUntil(t *testing.T, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition not met within %s", timeout)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func newServer(t *testing.T, tenantEnabled bool) *httptest.Server {
	return newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = tenantEnabled
	})
}

func newServerWith(t *testing.T, mutate func(*config.Config)) *httptest.Server {
	srv, _ := newServerWithApp(t, mutate)
	return srv
}

func newServerWithApp(t *testing.T, mutate func(*config.Config)) (*httptest.Server, *app.App) {
	t.Helper()
	cfg := *baseCfg
	cfg.Features = make(map[string]bool, len(baseCfg.Features))
	for k, v := range baseCfg.Features {
		cfg.Features[k] = v
	}
	cfg.Tenant.BaseDomain = "app.test"
	if mutate != nil {
		mutate(&cfg)
	}
	a := app.New(&cfg, cache.NewMemory())
	srv := httptest.NewServer(router.New(a))
	t.Cleanup(func() {
		srv.Close()
		_ = a.Close()
	})
	return srv, a
}

// ---------------- HTTP client ----------------

type envelope struct {
	Code      int               `json:"code"`
	Message   string            `json:"message"`
	Data      json.RawMessage   `json:"data"`
	RequestID string            `json:"requestId"`
	Errors    []json.RawMessage `json:"errors"`
}

type client struct {
	t      *testing.T
	base   string
	token  string
	locale string
}

func newClient(t *testing.T, srv *httptest.Server) *client {
	return &client{t: t, base: srv.URL + router.BasePath}
}

func (c *client) do(method, path string, body any) (int, envelope) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.locale != "" {
		req.Header.Set("Accept-Language", c.locale)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	var env envelope
	raw, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(raw, &env); err != nil {
		c.t.Fatalf("%s %s: invalid envelope %q", method, path, raw)
	}
	if env.RequestID == "" {
		c.t.Errorf("%s %s: missing requestId", method, path)
	}
	return res.StatusCode, env
}

// ok 断言成功并解析 data。
func (c *client) ok(method, path string, body any, out any) {
	c.t.Helper()
	status, env := c.do(method, path, body)
	if status != http.StatusOK || env.Code != 0 {
		c.t.Fatalf("%s %s: expected success, got http=%d code=%d msg=%s errors=%s", method, path, status, env.Code, env.Message, env.Errors)
	}
	if out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			c.t.Fatalf("%s %s: decode data: %v (%s)", method, path, err, env.Data)
		}
	}
}

// fail 断言失败的 HTTP 状态码与业务码。
func (c *client) fail(method, path string, body any, wantHTTP, wantCode int) envelope {
	c.t.Helper()
	status, env := c.do(method, path, body)
	if status != wantHTTP || env.Code != wantCode {
		c.t.Fatalf("%s %s: expected http=%d code=%d, got http=%d code=%d msg=%s", method, path, wantHTTP, wantCode, status, env.Code, env.Message)
	}
	if env.Code/100 != status {
		c.t.Errorf("code %d does not match http status %d", env.Code, status)
	}
	return env
}

type tokenPair struct {
	AccessToken   string `json:"accessToken"`
	RefreshToken  string `json:"refreshToken"`
	ExpiresIn     int    `json:"expiresIn"`
	MustChangePwd bool   `json:"mustChangePwd"`
}

func (c *client) login(tenantCode, username, password string) tokenPair {
	c.t.Helper()
	var tp tokenPair
	c.ok("POST", "/auth/login", map[string]string{"tenantCode": tenantCode, "username": username, "password": password}, &tp)
	c.token = tp.AccessToken
	return tp
}

type idResult struct {
	ID string `json:"id"`
}

type currentUser struct {
	User struct {
		ID            string `json:"id"`
		Username      string `json:"username"`
		MustChangePwd bool   `json:"mustChangePwd"`
	} `json:"user"`
	Tenant struct {
		ID         string `json:"id"`
		Code       string `json:"code"`
		IsPlatform bool   `json:"isPlatform"`
	} `json:"tenant"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions"`
	IsSuperAdmin bool     `json:"isSuperAdmin"`
}

type node struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Code     string `json:"code"`
	Children []node `json:"children"`
}

func flatten(nodes []node) []node {
	var out []node
	for _, n := range nodes {
		out = append(out, n)
		out = append(out, flatten(n.Children)...)
	}
	return out
}

func titles(nodes []node) []string {
	var out []string
	for _, n := range flatten(nodes) {
		out = append(out, n.Title)
	}
	return out
}

type page struct {
	Total int               `json:"total"`
	Items []json.RawMessage `json:"items"`
}

func (c *client) me() currentUser {
	c.t.Helper()
	var u currentUser
	c.ok("GET", "/auth/me", nil, &u)
	return u
}
