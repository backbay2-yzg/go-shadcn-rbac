package featuresvc

import (
	"slices"
	"testing"

	"rbac/server/internal/config"
)

func TestFeatureServiceFailClosedAndSpecialFlags(t *testing.T) {
	t.Run("empty feature always allowed, unknown feature defaults to false", func(t *testing.T) {
		svc := New(&config.Config{
			App:    config.AppConfig{Env: "dev"},
			Tenant: config.TenantConfig{Enabled: false},
		})
		if !svc.Enabled("") || !svc.Enabled("   ") {
			t.Fatal("empty feature should always be enabled")
		}
		for _, name := range []string{"tenant", "devtools", "notice", "job", "unknown_flag"} {
			if svc.Enabled(name) {
				t.Fatalf("feature %q should default to disabled", name)
			}
		}
		list := svc.EnabledList()
		if list == nil || len(list) != 0 {
			t.Fatalf("EnabledList() = %#v, want non-nil empty slice", list)
		}
	})

	t.Run("tenant switch follows tenant.enabled exclusively", func(t *testing.T) {
		off := New(&config.Config{
			App:      config.AppConfig{Env: "dev"},
			Tenant:   config.TenantConfig{Enabled: false},
			Features: map[string]bool{"tenant": true},
		})
		if off.Enabled(FeatureTenant) {
			t.Fatal("features.tenant must not override tenant.enabled=false")
		}
		if slices.Contains(off.EnabledList(), FeatureTenant) {
			t.Fatalf("EnabledList should not contain tenant: %v", off.EnabledList())
		}

		on := New(&config.Config{
			App:      config.AppConfig{Env: "prod"},
			Tenant:   config.TenantConfig{Enabled: true},
			Features: map[string]bool{"tenant": false},
		})
		if !on.Enabled(FeatureTenant) {
			t.Fatal("tenant.enabled=true should enable tenant regardless of features.tenant")
		}
		if !slices.Equal(on.EnabledList(), []string{"tenant"}) {
			t.Fatalf("EnabledList() = %v, want [tenant]", on.EnabledList())
		}
	})

	t.Run("devtools only allowed in dev env", func(t *testing.T) {
		devOn := New(&config.Config{
			App:      config.AppConfig{Env: "dev"},
			Features: map[string]bool{"devtools": true, "notice": true, "job": false},
		})
		if !devOn.Enabled(FeatureDevTools) || !devOn.Enabled(FeatureNotice) || devOn.Enabled(FeatureJob) {
			t.Fatal("unexpected dev feature evaluation")
		}
		if !slices.Equal(devOn.EnabledList(), []string{"devtools", "notice"}) {
			t.Fatalf("dev EnabledList() = %v, want [devtools notice]", devOn.EnabledList())
		}

		for _, env := range []string{"prod", "staging", ""} {
			nonDev := New(&config.Config{
				App:      config.AppConfig{Env: env},
				Features: map[string]bool{"devtools": true, "notice": true},
			})
			if nonDev.Enabled(FeatureDevTools) {
				t.Fatalf("devtools must be disabled when app.env=%q", env)
			}
			if !slices.Equal(nonDev.EnabledList(), []string{"notice"}) {
				t.Fatalf("env=%q EnabledList() = %v, want [notice]", env, nonDev.EnabledList())
			}
		}
	})

	t.Run("normalizes case/whitespace and isolates source map", func(t *testing.T) {
		raw := map[string]bool{" Notice ": true, "Server-Monitor": true}
		svc := New(&config.Config{
			App:      config.AppConfig{Env: "dev"},
			Features: raw,
		})
		raw["notice"] = false
		raw["job"] = true

		if !svc.Enabled("NOTICE") || !svc.Enabled(" server-monitor ") {
			t.Fatal("case/whitespace normalization failed")
		}
		if svc.Enabled("job") {
			t.Fatal("mutating source map should not affect service")
		}
		if !slices.Equal(svc.EnabledList(), []string{"notice", "server-monitor"}) {
			t.Fatalf("EnabledList() = %v", svc.EnabledList())
		}
	})
}
