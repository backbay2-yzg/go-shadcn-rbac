package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 应用配置。加载顺序：默认值 -> YAML 文件 -> 环境变量（APP_ 前缀）。
type Config struct {
	App       AppConfig       `yaml:"app"`
	Server    ServerConfig    `yaml:"server"`
	Tenant    TenantConfig    `yaml:"tenant"`
	Database  DatabaseConfig  `yaml:"database"`
	Redis     RedisConfig     `yaml:"redis"`
	JWT       JWTConfig       `yaml:"jwt"`
	Log       LogConfig       `yaml:"log"`
	Snowflake SnowflakeConfig `yaml:"snowflake"`
	Security  SecurityConfig  `yaml:"security"`
}

type AppConfig struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
	Env     string `yaml:"env"` // dev | prod
}

type ServerConfig struct {
	Addr        string   `yaml:"addr"`
	CORSOrigins []string `yaml:"corsOrigins"`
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
	LoginMaxFailures int           `yaml:"loginMaxFailures"` // 同一账号连续失败次数上限
	LoginLockTime    time.Duration `yaml:"loginLockTime"`
}

func defaults() *Config {
	return &Config{
		App:    AppConfig{Name: "RBAC Admin", Version: "1.0.0", Env: "dev"},
		Server: ServerConfig{Addr: ":8080", CORSOrigins: []string{"*"}},
		Tenant: TenantConfig{Enabled: false, DefaultTenantID: 1, Resolvers: []string{"subdomain", "code"}},
		Database: DatabaseConfig{
			Driver:        "postgres",
			MigrationsDir: "../../db/migrations",
			LogLevel:      "warn",
			MaxOpenConns:  50,
			MaxIdleConns:  10,
		},
		JWT:       JWTConfig{Issuer: "rbac-base", AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour},
		Log:       LogConfig{Level: "info", Format: "text"},
		Snowflake: SnowflakeConfig{Node: 1},
		Security:  SecurityConfig{LoginMaxFailures: 5, LoginLockTime: 15 * time.Minute},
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
	applyEnv(cfg)
	return cfg, cfg.Validate()
}

func applyEnv(c *Config) {
	str := func(key string, dst *string) {
		if v, ok := os.LookupEnv(key); ok {
			*dst = v
		}
	}
	str("APP_ENV", &c.App.Env)
	str("APP_SERVER_ADDR", &c.Server.Addr)
	str("APP_DATABASE_DRIVER", &c.Database.Driver)
	str("APP_DATABASE_DSN", &c.Database.DSN)
	str("APP_DATABASE_MIGRATIONS_DIR", &c.Database.MigrationsDir)
	str("APP_REDIS_ADDR", &c.Redis.Addr)
	str("APP_REDIS_PASSWORD", &c.Redis.Password)
	str("APP_JWT_SECRET", &c.JWT.Secret)
	str("APP_TENANT_BASE_DOMAIN", &c.Tenant.BaseDomain)
	if v, ok := os.LookupEnv("APP_TENANT_ENABLED"); ok {
		c.Tenant.Enabled, _ = strconv.ParseBool(v)
	}
	if v, ok := os.LookupEnv("APP_DATABASE_AUTO_MIGRATE"); ok {
		c.Database.AutoMigrate, _ = strconv.ParseBool(v)
	}
	if v, ok := os.LookupEnv("APP_SERVER_CORS_ORIGINS"); ok {
		c.Server.CORSOrigins = strings.Split(v, ",")
	}
}

func (c *Config) Validate() error {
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
	if c.Tenant.DefaultTenantID <= 0 {
		return fmt.Errorf("tenant.defaultTenantId must be positive")
	}
	return nil
}

// IsProd 是否生产环境。
func (c *Config) IsProd() bool { return c.App.Env == "prod" }
