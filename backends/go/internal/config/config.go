package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"rbac/server/internal/pkg/security"
)

// Config 应用配置。加载顺序：默认值 -> YAML 文件 -> 环境变量（APP_ 前缀）。
type Config struct {
	App           AppConfig                      `yaml:"app"`
	Server        ServerConfig                   `yaml:"server"`
	Tenant        TenantConfig                   `yaml:"tenant"`
	Features      map[string]bool                `yaml:"features"`
	Database      DatabaseConfig                 `yaml:"database"`
	Redis         RedisConfig                    `yaml:"redis"`
	JWT           JWTConfig                      `yaml:"jwt"`
	Log           LogConfig                      `yaml:"log"`
	Snowflake     SnowflakeConfig                `yaml:"snowflake"`
	Security      SecurityConfig                 `yaml:"security"`
	Storage       StorageConfig                  `yaml:"storage"`
	OAuth         map[string]OAuthProviderConfig `yaml:"oauth"`
	Observability ObservabilityConfig            `yaml:"observability"`
}

type ObservabilityConfig struct {
	MetricsEnabled bool   `yaml:"metricsEnabled"` // 是否暴露 Prometheus /metrics 端点（默认 true；prod 环境需同时配置 metricsToken）
	MetricsToken   string `yaml:"metricsToken"`   // 可选 /metrics 访问令牌（Bearer 或 X-Metrics-Token；prod 环境强制要求）
}

type OAuthProviderConfig struct {
	Type         string   `yaml:"type"` // oidc | github
	Label        string   `yaml:"label"`
	ClientID     string   `yaml:"clientId"`
	ClientSecret string   `yaml:"clientSecret"`
	AuthURL      string   `yaml:"authUrl"`
	TokenURL     string   `yaml:"tokenUrl"`
	UserInfoURL  string   `yaml:"userInfoUrl"`
	Scopes       []string `yaml:"scopes"`
	RedirectURL  string   `yaml:"redirectUrl"`
	Enabled      bool     `yaml:"enabled"`
}

type AppConfig struct {
	Name     string `yaml:"name"`
	Version  string `yaml:"version"`
	Env      string `yaml:"env"`      // dev | prod
	DemoMode bool   `yaml:"demoMode"` // 演示保护模式：放行登录/只读浏览，拦截非白名单写操作（40305）
}

type ServerConfig struct {
	Addr           string   `yaml:"addr"`
	CORSOrigins    []string `yaml:"corsOrigins"`
	TrustedProxies []string `yaml:"trustedProxies"` // 可信反向代理 IP/CIDR（默认 nil 表示不信任任何代理，防止 X-Forwarded-For 伪造）
}

type TenantConfig struct {
	Enabled         bool     `yaml:"enabled"`
	DefaultTenantID int64    `yaml:"defaultTenantId"`
	BaseDomain      string   `yaml:"baseDomain"` // 子域名识别的根域名，如 app.example.com
	Resolvers       []string `yaml:"resolvers"`  // subdomain | code，按顺序尝试
}

type DatabaseConfig struct {
	Driver        string `yaml:"driver"` // postgres | mysql
	DSN           string `yaml:"dsn"`
	MigrationsDir string `yaml:"migrationsDir"` // 包含 postgres/ 与 mysql/ 子目录
	AutoMigrate   bool   `yaml:"autoMigrate"`   // serve 启动时自动执行迁移
	LogLevel      string `yaml:"logLevel"`      // silent | error | warn | info
	MaxOpenConns  int    `yaml:"maxOpenConns"`
	MaxIdleConns  int    `yaml:"maxIdleConns"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"` // 为空则使用进程内缓存（仅适合单实例）
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type JWTConfig struct {
	Secret     string        `yaml:"secret"`
	Issuer     string        `yaml:"issuer"`
	AccessTTL  time.Duration `yaml:"accessTtl"`
	RefreshTTL time.Duration `yaml:"refreshTtl"`
}

type LogConfig struct {
	Level  string `yaml:"level"`  // debug | info | warn | error
	Format string `yaml:"format"` // text | json
}

type SnowflakeConfig struct {
	Node int64 `yaml:"node"`
}

type SecurityConfig struct {
	LoginMaxFailures     int           `yaml:"loginMaxFailures"`     // 同一账号连续失败次数上限
	LoginLockTime        time.Duration `yaml:"loginLockTime"`
	TurnstileSecret      string        `yaml:"turnstileSecret"`      // 可选 Cloudflare Turnstile 密钥（非空时切换为 Turnstile 验证）
	EncryptionKey        string        `yaml:"encryptionKey"`        // 可选敏感配置加密密钥（至少 32 字符；留空时由 jwt.secret 域隔离派生）
	AllowPrivateOutbound bool          `yaml:"allowPrivateOutbound"` // 是否允许出站通知/S3/OAuth 访问内网或回环地址（默认 false，开发测试连本地 MinIO 可开启）
}

type StorageConfig struct {
	LocalDir         string `yaml:"localDir"`         // 可选覆盖本地存储默认根目录（测试/容器挂载用）
	LocalAllowedRoot string `yaml:"localAllowedRoot"` // 可选本地存储允许的根目录边界（非空时限制所有 local 存储配置必须落在该目录内）
}

func defaults() *Config {
	return &Config{
		App:      AppConfig{Name: "RBAC Admin", Version: "1.0.0", Env: "dev"},
		Server:   ServerConfig{Addr: ":8080", CORSOrigins: []string{"*"}},
		Tenant:   TenantConfig{Enabled: false, DefaultTenantID: 1, Resolvers: []string{"subdomain", "code"}},
		Features: map[string]bool{},
		Database: DatabaseConfig{
			Driver:        "postgres",
			MigrationsDir: "../../db/migrations",
			LogLevel:      "warn",
			MaxOpenConns:  50,
			MaxIdleConns:  10,
		},
		JWT:       JWTConfig{Issuer: "rbac-base", AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour},
		Log:       LogConfig{Level: "info", Format: "text"},
		Snowflake:     SnowflakeConfig{Node: 1},
		Security:      SecurityConfig{LoginMaxFailures: 5, LoginLockTime: 15 * time.Minute},
		Observability: ObservabilityConfig{MetricsEnabled: true},
	}
}

// Load 读取配置文件；path 为空或文件不存在时仅使用默认值与环境变量。
func Load(path string) (*Config, error) {
	cfg := defaults()
	if path != "" {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("parse config %s: %w", path, err)
			}
		case !os.IsNotExist(err):
			return nil, err
		}
	}
	if err := applyEnv(cfg); err != nil {
		return nil, err
	}
	return cfg, cfg.Validate()
}

func applyEnv(c *Config) error {
	str := func(key string, dst *string) {
		if v, ok := os.LookupEnv(key); ok {
			*dst = v
		}
	}
	str("APP_ENV", &c.App.Env)
	str("APP_SERVER_ADDR", &c.Server.Addr)
	if _, hasAddr := os.LookupEnv("APP_SERVER_ADDR"); !hasAddr {
		if rawPort, ok := os.LookupEnv("PORT"); ok {
			if p := strings.TrimSpace(rawPort); p != "" {
				n, err := strconv.Atoi(p)
				if err != nil || n < 1 || n > 65535 {
					return fmt.Errorf("invalid PORT %q", rawPort)
				}
				c.Server.Addr = ":" + strconv.Itoa(n)
			}
		}
	}
	str("APP_DATABASE_DRIVER", &c.Database.Driver)
	str("APP_DATABASE_DSN", &c.Database.DSN)
	if _, hasDSN := os.LookupEnv("APP_DATABASE_DSN"); !hasDSN {
		if rawURL, ok := os.LookupEnv("DATABASE_URL"); ok {
			if s := strings.TrimSpace(rawURL); s != "" {
				c.Database.DSN = s
			}
		}
	}
	str("APP_DATABASE_MIGRATIONS_DIR", &c.Database.MigrationsDir)
	str("APP_REDIS_ADDR", &c.Redis.Addr)
	str("APP_REDIS_PASSWORD", &c.Redis.Password)
	str("APP_JWT_SECRET", &c.JWT.Secret)
	str("APP_SECURITY_ENCRYPTION_KEY", &c.Security.EncryptionKey)
	str("APP_SECURITY_TURNSTILE_SECRET", &c.Security.TurnstileSecret)
	str("APP_STORAGE_LOCAL_DIR", &c.Storage.LocalDir)
	str("APP_STORAGE_LOCAL_ALLOWED_ROOT", &c.Storage.LocalAllowedRoot)
	str("APP_OBSERVABILITY_METRICS_TOKEN", &c.Observability.MetricsToken)
	str("APP_TENANT_BASE_DOMAIN", &c.Tenant.BaseDomain)
	if v, ok := os.LookupEnv("APP_REDIS_DB"); ok {
		if s := strings.TrimSpace(v); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil {
				return fmt.Errorf("invalid APP_REDIS_DB %q: %w", v, err)
			}
			c.Redis.DB = n
		}
	}
	if v, ok := os.LookupEnv("APP_SNOWFLAKE_NODE"); ok {
		if s := strings.TrimSpace(v); s != "" {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid APP_SNOWFLAKE_NODE %q: %w", v, err)
			}
			c.Snowflake.Node = n
		}
	}
	if v, ok := os.LookupEnv("APP_SECURITY_ALLOW_PRIVATE_OUTBOUND"); ok {
		c.Security.AllowPrivateOutbound, _ = strconv.ParseBool(v)
	}
	if v, ok := os.LookupEnv("APP_OBSERVABILITY_METRICS_ENABLED"); ok {
		c.Observability.MetricsEnabled, _ = strconv.ParseBool(v)
	}
	if v, ok := os.LookupEnv("APP_DEMO_MODE"); ok {
		c.App.DemoMode, _ = strconv.ParseBool(strings.TrimSpace(v))
	}
	if v, ok := os.LookupEnv("APP_TENANT_ENABLED"); ok {
		c.Tenant.Enabled, _ = strconv.ParseBool(v)
	}
	if v, ok := os.LookupEnv("APP_DATABASE_AUTO_MIGRATE"); ok {
		c.Database.AutoMigrate, _ = strconv.ParseBool(v)
	}
	if v, ok := os.LookupEnv("APP_SERVER_CORS_ORIGINS"); ok {
		var origins []string
		for _, o := range strings.Split(v, ",") {
			if o = strings.TrimSpace(o); o != "" {
				origins = append(origins, o)
			}
		}
		c.Server.CORSOrigins = origins
	}
	if v, ok := os.LookupEnv("APP_SERVER_TRUSTED_PROXIES"); ok {
		var proxies []string
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				proxies = append(proxies, p)
			}
		}
		c.Server.TrustedProxies = proxies
	}
	if v, ok := os.LookupEnv("APP_FEATURES"); ok {
		if c.Features == nil {
			c.Features = map[string]bool{}
		}
		for _, item := range strings.Split(v, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			k, raw, hasEq := strings.Cut(item, "=")
			k = strings.ToLower(strings.TrimSpace(k))
			if k == "" {
				continue
			}
			if !hasEq {
				c.Features[k] = true
				continue
			}
			if b, err := strconv.ParseBool(strings.TrimSpace(raw)); err == nil {
				c.Features[k] = b
			}
		}
	}
	return nil
}

var placeholderJWTSecrets = map[string]bool{
	"change-me-in-production-at-least-32-chars!!":        true,
	"replace-this-secret-with-at-least-32-chars-in-prod!": true,
	"replace-with-a-strong-secret-at-least-32-chars":     true,
}

func (c *Config) Validate() error {
	c.App.Env = strings.ToLower(strings.TrimSpace(c.App.Env))
	switch c.App.Env {
	case "dev", "prod":
	default:
		return fmt.Errorf("app.env must be dev or prod, got %q", c.App.Env)
	}
	switch c.Database.Driver {
	case "postgres", "mysql":
	default:
		return fmt.Errorf("database.driver must be postgres or mysql, got %q", c.Database.Driver)
	}
	if c.Database.DSN == "" {
		return fmt.Errorf("database.dsn is required (or set APP_DATABASE_DSN)")
	}
	if len(c.JWT.Secret) < 32 {
		return fmt.Errorf("jwt.secret must be at least 32 characters (or set APP_JWT_SECRET)")
	}
	if c.IsProd() && placeholderJWTSecrets[strings.TrimSpace(c.JWT.Secret)] {
		return fmt.Errorf("jwt.secret must not use a default placeholder secret in prod")
	}
	if c.Security.EncryptionKey != "" && len(c.Security.EncryptionKey) < 32 {
		return fmt.Errorf("security.encryptionKey must be at least 32 characters (or leave empty to derive from jwt.secret)")
	}
	if c.Snowflake.Node < 0 || c.Snowflake.Node > 1023 {
		return fmt.Errorf("snowflake.node must be between 0 and 1023, got %d", c.Snowflake.Node)
	}
	if c.Redis.DB < 0 {
		return fmt.Errorf("redis.db must be non-negative, got %d", c.Redis.DB)
	}
	if c.Tenant.DefaultTenantID <= 0 {
		return fmt.Errorf("tenant.defaultTenantId must be positive")
	}
	return nil
}

// IsProd 是否生产环境。
func (c *Config) IsProd() bool { return strings.EqualFold(strings.TrimSpace(c.App.Env), "prod") }

// IsDemo 是否处于演示保护模式。
func (c *Config) IsDemo() bool { return c.App.DemoMode }

// EffectiveEncryptionKey 返回敏感数据加密密钥（优先 security.encryptionKey，否则基于 jwt.secret 域隔离派生）。
func (c *Config) EffectiveEncryptionKey() string {
	if c.Security.EncryptionKey != "" {
		return c.Security.EncryptionKey
	}
	if c.JWT.Secret == "" {
		return ""
	}
	return security.DeriveKey(c.JWT.Secret, "rbac:encryption:v1")
}
