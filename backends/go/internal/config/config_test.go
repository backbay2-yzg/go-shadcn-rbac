package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFeaturesYAMLAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	content := `
app:
  env: dev
database:
  driver: postgres
  dsn: "host=127.0.0.1 dbname=rbac"
jwt:
  secret: "0123456789abcdef0123456789abcdef"
features:
  notice: true
  job: true
  devtools: false
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("APP_FEATURES", "job=false, server-monitor=true, devtools, bad=notabool")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Features["notice"] {
		t.Fatal("expected notice=true from yaml")
	}
	if cfg.Features["job"] {
		t.Fatal("expected job=false from APP_FEATURES override")
	}
	if !cfg.Features["server-monitor"] {
		t.Fatal("expected server-monitor=true from APP_FEATURES")
	}
	if !cfg.Features["devtools"] {
		t.Fatal("expected bare devtools key in APP_FEATURES to enable devtools")
	}
	if _, ok := cfg.Features["bad"]; ok {
		t.Fatal("invalid boolean in APP_FEATURES should be ignored")
	}
}

func TestConfigSecurityValidationAndDerivedKey(t *testing.T) {
	cfg := defaults()
	cfg.Database.DSN = "host=127.0.0.1 dbname=rbac"
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.Security.EncryptionKey = "short-key"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected short encryptionKey to fail validation")
	}

	cfg.Security.EncryptionKey = ""
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	derived := cfg.EffectiveEncryptionKey()
	if derived == "" || derived == cfg.JWT.Secret {
		t.Fatalf("expected domain-separated derived key, got %q", derived)
	}

	cfg.Security.EncryptionKey = "abcdef0123456789abcdef0123456789"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected 32-char encryptionKey valid: %v", err)
	}
	if cfg.EffectiveEncryptionKey() != cfg.Security.EncryptionKey {
		t.Fatal("expected explicit encryptionKey to take precedence")
	}
}

func TestConfigNewEnvOverrides(t *testing.T) {
	t.Setenv("APP_DATABASE_DSN", "host=127.0.0.1 dbname=rbac")
	t.Setenv("APP_JWT_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("APP_SERVER_TRUSTED_PROXIES", "127.0.0.1, 10.0.0.0/8")
	t.Setenv("APP_SECURITY_ALLOW_PRIVATE_OUTBOUND", "true")
	t.Setenv("APP_STORAGE_LOCAL_ALLOWED_ROOT", "/var/data/uploads")
	t.Setenv("APP_OBSERVABILITY_METRICS_ENABLED", "false")
	t.Setenv("APP_OBSERVABILITY_METRICS_TOKEN", "prom-secret")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Server.TrustedProxies) != 2 || cfg.Server.TrustedProxies[0] != "127.0.0.1" || cfg.Server.TrustedProxies[1] != "10.0.0.0/8" {
		t.Fatalf("unexpected trusted proxies: %#v", cfg.Server.TrustedProxies)
	}
	if !cfg.Security.AllowPrivateOutbound {
		t.Fatal("expected AllowPrivateOutbound=true")
	}
	if cfg.Storage.LocalAllowedRoot != "/var/data/uploads" {
		t.Fatalf("unexpected LocalAllowedRoot: %q", cfg.Storage.LocalAllowedRoot)
	}
	if cfg.Observability.MetricsEnabled || cfg.Observability.MetricsToken != "prom-secret" {
		t.Fatalf("unexpected observability config: %+v", cfg.Observability)
	}
}

func TestConfigProdHardeningAndEnvParsing(t *testing.T) {
	// Normalize APP_ENV, parse APP_SNOWFLAKE_NODE, APP_REDIS_DB, and clean APP_SERVER_CORS_ORIGINS
	t.Setenv("APP_ENV", "  PROD ")
	t.Setenv("APP_DATABASE_DSN", "host=127.0.0.1 dbname=rbac")
	t.Setenv("APP_JWT_SECRET", "real-prod-secret-0123456789abcdef")
	t.Setenv("APP_SNOWFLAKE_NODE", "42")
	t.Setenv("APP_REDIS_DB", "3")
	t.Setenv("APP_SERVER_CORS_ORIGINS", " https://a.example.com , , https://b.example.com, ")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load valid prod config: %v", err)
	}
	if cfg.App.Env != "prod" || !cfg.IsProd() {
		t.Fatalf("expected normalized prod env, got %q", cfg.App.Env)
	}
	if cfg.Snowflake.Node != 42 || cfg.Redis.DB != 3 {
		t.Fatalf("unexpected node/db: node=%d db=%d", cfg.Snowflake.Node, cfg.Redis.DB)
	}
	if len(cfg.Server.CORSOrigins) != 2 || cfg.Server.CORSOrigins[0] != "https://a.example.com" || cfg.Server.CORSOrigins[1] != "https://b.example.com" {
		t.Fatalf("unexpected CORSOrigins: %#v", cfg.Server.CORSOrigins)
	}

	// Reject BOTH placeholder secrets in prod (but allow in dev)
	for _, placeholder := range []string{
		"change-me-in-production-at-least-32-chars!!",
		"replace-this-secret-with-at-least-32-chars-in-prod!",
	} {
		c := defaults()
		c.Database.DSN = "host=127.0.0.1 dbname=rbac"
		c.App.Env = "PROD"
		c.JWT.Secret = placeholder
		if err := c.Validate(); err == nil {
			t.Errorf("expected prod validation to reject placeholder secret %q", placeholder)
		}
		c.App.Env = "dev"
		if err := c.Validate(); err != nil {
			t.Errorf("dev should allow placeholder secret %q, got %v", placeholder, err)
		}
	}

	// Reject invalid app.env and out-of-range snowflake.node
	cBadEnv := defaults()
	cBadEnv.Database.DSN = "host=127.0.0.1 dbname=rbac"
	cBadEnv.JWT.Secret = "real-prod-secret-0123456789abcdef"
	cBadEnv.App.Env = "staging"
	if err := cBadEnv.Validate(); err == nil {
		t.Fatal("expected invalid app.env to fail")
	}

	for _, badNode := range []int64{-1, 1024} {
		cBadNode := defaults()
		cBadNode.Database.DSN = "host=127.0.0.1 dbname=rbac"
		cBadNode.JWT.Secret = "real-prod-secret-0123456789abcdef"
		cBadNode.Snowflake.Node = badNode
		if err := cBadNode.Validate(); err == nil {
			t.Errorf("expected snowflake.node=%d to fail validation", badNode)
		}
	}
}

func TestConfigDemoModeAndCloudEnvFallbacks(t *testing.T) {
	// 1. PORT and DATABASE_URL fallbacks + APP_DEMO_MODE
	t.Run("cloud fallbacks and demo mode", func(t *testing.T) {
		t.Setenv("PORT", "10000")
		t.Setenv("DATABASE_URL", "postgresql://user:pass@ep-demo.neon.tech/neondb?sslmode=require")
		t.Setenv("APP_JWT_SECRET", "real-demo-secret-0123456789abcdef")
		t.Setenv("APP_DEMO_MODE", "true")

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Server.Addr != ":10000" {
			t.Fatalf("expected Addr=:10000 from PORT, got %q", cfg.Server.Addr)
		}
		if cfg.Database.DSN != "postgresql://user:pass@ep-demo.neon.tech/neondb?sslmode=require" {
			t.Fatalf("expected DSN from DATABASE_URL, got %q", cfg.Database.DSN)
		}
		if !cfg.IsDemo() {
			t.Fatal("expected IsDemo()=true")
		}
	})

	// 2. Explicit APP_SERVER_ADDR and APP_DATABASE_DSN take precedence over PORT / DATABASE_URL
	t.Run("explicit APP_* overrides cloud fallbacks", func(t *testing.T) {
		t.Setenv("PORT", "10000")
		t.Setenv("APP_SERVER_ADDR", "127.0.0.1:9090")
		t.Setenv("DATABASE_URL", "postgresql://fallback/db")
		t.Setenv("APP_DATABASE_DSN", "host=127.0.0.1 dbname=explicit")
		t.Setenv("APP_JWT_SECRET", "real-demo-secret-0123456789abcdef")

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Server.Addr != "127.0.0.1:9090" {
			t.Fatalf("APP_SERVER_ADDR should win over PORT, got %q", cfg.Server.Addr)
		}
		if cfg.Database.DSN != "host=127.0.0.1 dbname=explicit" {
			t.Fatalf("APP_DATABASE_DSN should win over DATABASE_URL, got %q", cfg.Database.DSN)
		}
		if cfg.IsDemo() {
			t.Fatal("expected IsDemo()=false by default")
		}
	})

	// 3. Invalid PORT fails fast
	t.Run("invalid PORT rejected", func(t *testing.T) {
		t.Setenv("PORT", "not-a-port")
		t.Setenv("DATABASE_URL", "postgresql://user:pass@host/db")
		t.Setenv("APP_JWT_SECRET", "real-demo-secret-0123456789abcdef")
		if _, err := Load(""); err == nil {
			t.Fatal("expected invalid PORT to fail")
		}
	})
}
