package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"rbac/server/internal/config"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/totp"
)

func TestSocialOIDC(t *testing.T) {
	freshDB(t)

	// 1. 默认关闭返回 40400
	srvOff := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
	})
	pubOff := newClient(t, srvOff)
	pubOff.fail("GET", "/public/oauth/providers", nil, 404, 40400)

	// 2. 启动离线本地 mock OIDC IdP（支持按 code 切换不同外部身份）
	var mu sync.Mutex
	userByToken := map[string]map[string]any{
		"tok-alice-verified": {
			"sub":            "oidc-sub-999",
			"name":           "OIDC Alice",
			"email":          "oidc-alice@example.com",
			"email_verified": true,
			"picture":        "https://example.com/a.png",
		},
		"tok-unverified": {
			"sub":            "oidc-sub-unverified",
			"name":           "Fake Alice",
			"email":          "oidc-unverified@example.com",
			"email_verified": false,
		},
		"tok-admin-email": {
			"sub":            "oidc-sub-admin-hijack",
			"name":           "Fake Admin",
			"email":          "admin@example.com",
			"email_verified": true,
		},
		"tok-bind": {
			"sub":            "oidc-sub-bind-123",
			"name":           "Bound Alice",
			"email":          "  Bound.Upper@Example.COM ",
			"email_verified": true,
			"picture":        "javascript:alert(1)",
		},
		"tok-disabled-user": {
			"sub":            "oidc-sub-disabled-user",
			"name":           "Disabled Bob",
			"email":          "disabled-bob@example.com",
			"email_verified": true,
		},
	}
	mockIdP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			code := r.FormValue("code")
			if r.FormValue("code_verifier") == "" || !strings.HasPrefix(code, "code:") {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": strings.TrimPrefix(code, "code:")})
		case "/userinfo":
			tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			mu.Lock()
			info, ok := userByToken[tok]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(info)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockIdP.Close()

	const allowedRedirect = "http://localhost:5173/oauth/callback"
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["social"] = true
		cfg.Features["mfa"] = true
		cfg.Security.AllowPrivateOutbound = true
		cfg.OAuth = map[string]config.OAuthProviderConfig{
			"google": {
				Type:         "oidc",
				Label:        "Google Workspace",
				ClientID:     "cid-123",
				ClientSecret: "csec-456",
				AuthURL:      mockIdP.URL + "/authorize",
				TokenURL:     mockIdP.URL + "/token",
				UserInfoURL:  mockIdP.URL + "/userinfo",
				RedirectURL:  allowedRedirect,
				Enabled:      true,
			},
		}
	})

	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")
	// 给 admin 设置邮箱以验证内置管理员拒绝邮箱自动绑定
	admin.ok("PUT", "/auth/profile", map[string]any{"nickname": "管理员", "email": "admin@example.com"}, nil)

	// 创建两个普通用户：一个已验证邮箱匹配，一个未验证邮箱测试
	admin.ok("POST", "/system/users", map[string]any{
		"username": "oidcalice", "password": "Password1", "nickname": "Alice",
		"email": "oidc-alice@example.com", "status": 1, "roleIds": []string{},
	}, nil)
	admin.ok("POST", "/system/users", map[string]any{
		"username": "unveruser", "password": "Password1", "nickname": "Unver",
		"email": "oidc-unverified@example.com", "status": 1, "roleIds": []string{},
	}, nil)

	pub := newClient(t, srv)
	var providers []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	}
	pub.ok("GET", "/public/oauth/providers", nil, &providers)
	if len(providers) != 1 || providers[0].Key != "google" {
		t.Fatalf("unexpected providers: %+v", providers)
	}

	// 拒绝不匹配的 redirectUri（防止开放重定向与授权码劫持）
	pub.fail("GET", "/public/oauth/google/authorize?redirectUri=https://evil.example/steal", nil, 400, 40001)

	getState := func(c *client) string {
		t.Helper()
		var authRes struct {
			AuthorizeURL string `json:"authorizeUrl"`
			State        string `json:"state"`
		}
		c.ok("GET", "/public/oauth/google/authorize?redirectUri="+allowedRedirect, nil, &authRes)
		if !strings.Contains(authRes.AuthorizeURL, "code_challenge_method=S256") || authRes.State == "" {
			t.Fatalf("unexpected authorize url: %+v", authRes)
		}
		return authRes.State
	}

	// 2a. email_verified=false 严禁自动绑定接管已有账号
	pub.fail("POST", "/public/oauth/google/callback", map[string]any{
		"code": "code:tok-unverified", "state": getState(pub),
	}, 400, 40001)

	// 2b. 即便 email_verified=true，也不允许自动绑定到内置管理员（super_admin）账号
	pub.fail("POST", "/public/oauth/google/callback", map[string]any{
		"code": "code:tok-admin-email", "state": getState(pub),
	}, 400, 40001)

	// 3. email_verified=true 且非内置角色 -> 回调登录自动匹配并绑定 oidcalice
	stAlice := getState(pub)
	var tokens struct {
		AccessToken string `json:"accessToken"`
	}
	pub.ok("POST", "/public/oauth/google/callback", map[string]any{
		"code":  "code:tok-alice-verified",
		"state": stAlice,
	}, &tokens)
	if tokens.AccessToken == "" {
		t.Fatal("expected accessToken from OIDC callback")
	}

	// 4. 重放同一 state 必须失败
	pub.fail("POST", "/public/oauth/google/callback", map[string]any{
		"code":  "code:tok-alice-verified",
		"state": stAlice,
	}, 400, 40001)

	// 5. Alice 开启 MFA 后，三方 OAuth 登录必须触发 MFA 二次挑战，不能绕过 MFA
	alice := newClient(t, srv)
	alice.token = tokens.AccessToken
	var mfaSetup struct {
		Secret string `json:"secret"`
	}
	alice.ok("POST", "/auth/me/mfa/setup", nil, &mfaSetup)
	totpCode, err := totp.CodeAt(mfaSetup.Secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	alice.ok("POST", "/auth/me/mfa/enable", map[string]any{"code": totpCode}, nil)

	var mfaChallenge struct {
		AccessToken string `json:"accessToken"`
		MFARequired bool   `json:"mfaRequired"`
		MFAToken    string `json:"mfaToken"`
	}
	pub.ok("POST", "/public/oauth/google/callback", map[string]any{
		"code":  "code:tok-alice-verified",
		"state": getState(pub),
	}, &mfaChallenge)
	if !mfaChallenge.MFARequired || mfaChallenge.MFAToken == "" || mfaChallenge.AccessToken != "" {
		t.Fatalf("expected OAuth login to enforce MFA challenge, got %+v", mfaChallenge)
	}

	// 6. BindMine 显式绑定 + 跨态隔离验证 + 查询 + 解绑
	// (6a) bind 态 state 不可被公开登录 callback 滥用
	bindStateForLogin := getState(alice)
	pub.fail("POST", "/public/oauth/google/callback", map[string]any{
		"code":  "code:tok-bind",
		"state": bindStateForLogin,
	}, 400, 40001)

	// (6b) login 态 state 不可被 BindMine 滥用（防 CSRF 账号绑定接管）
	loginStateForBind := getState(pub)
	alice.fail("POST", "/auth/me/socials/google/bind", map[string]any{
		"code":  "code:tok-bind",
		"state": loginStateForBind,
	}, 400, 40001)

	// (6c) 非法 Bearer 发起 authorize 必须返回 401，禁止静默降级为 login 态
	badAuthCli := newClient(t, srv)
	badAuthCli.token = "invalid.jwt.token"
	badAuthCli.fail("GET", "/public/oauth/google/authorize?redirectUri="+allowedRedirect, nil, 401, 40100)

	// (6d) 正常 bind 态 state 绑定成功，非 http(s) 头像被清洗且邮箱规范为小写，同时审计日志脱敏 OAuth code
	bindState := getState(alice)
	alice.ok("POST", "/auth/me/socials/google/bind", map[string]any{
		"code":  "code:tok-bind",
		"state": bindState,
	}, nil)

	var socials []struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
		OpenID   string `json:"openId"`
		Email    string `json:"email"`
		Avatar   string `json:"avatar"`
	}
	alice.ok("GET", "/auth/me/socials", nil, &socials)
	if len(socials) != 2 {
		t.Fatalf("expected 2 bound socials, got %+v", socials)
	}
	for _, s := range socials {
		switch s.OpenID {
		case "oidc-sub-bind-123":
			if s.Avatar != "" {
				t.Fatalf("BindMine must strip non-http(s) avatar, got %q", s.Avatar)
			}
			if s.Email != "bound.upper@example.com" {
				t.Fatalf("BindMine must normalize email to lowercase, got %q", s.Email)
			}
		case "oidc-sub-999":
			if s.Avatar != "https://example.com/a.png" {
				t.Fatalf("valid https avatar should be preserved, got %q", s.Avatar)
			}
		}
	}
	pollUntil(t, 3*time.Second, func() bool {
		var opLogs struct {
			Items []struct {
				Operation   string  `json:"operation"`
				RequestBody *string `json:"requestBody"`
			} `json:"items"`
		}
		admin.ok("GET", "/monitor/operation-logs?keyword=bindMySocial", nil, &opLogs)
		for _, item := range opLogs.Items {
			if item.Operation == "bindMySocial" && item.RequestBody != nil {
				if strings.Contains(*item.RequestBody, "tok-bind") {
					t.Fatalf("bindMySocial OAuth code leaked in sys_operation_log: %s", *item.RequestBody)
				}
				if strings.Contains(*item.RequestBody, `"code":"******"`) {
					return true
				}
			}
		}
		return false
	})
	for _, s := range socials {
		alice.ok("DELETE", "/auth/me/socials/"+s.ID, nil, nil)
	}
	alice.ok("GET", "/auth/me/socials", nil, &socials)
	if len(socials) != 0 {
		t.Fatalf("expected 0 socials after unbind, got %d", len(socials))
	}

	// 7. 已停用账号即使开启自助注册也不能经 OAuth 自动建号绕过封禁（直接返回 40302 且不新增用户）
	admin.ok("POST", "/system/users", map[string]any{
		"username": "disabled_bob", "password": "Password1", "nickname": "Disabled Bob",
		"email": "disabled-bob@example.com", "status": 2, "roleIds": []string{},
	}, nil)
	vTrue := "true"
	if err := db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "security.register.enabled").Update("config_value", &vTrue).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		vFalse := "false"
		_ = db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "security.register.enabled").Update("config_value", &vFalse).Error
	})
	var beforeUsers page
	admin.ok("GET", "/system/users?pageSize=100", nil, &beforeUsers)
	pub.fail("POST", "/public/oauth/google/callback", map[string]any{
		"code":  "code:tok-disabled-user",
		"state": getState(pub),
	}, 403, 40302)
	var afterUsers page
	admin.ok("GET", "/system/users?pageSize=100", nil, &afterUsers)
	if afterUsers.Total != beforeUsers.Total {
		t.Fatalf("disabled user OAuth attempt must not provision duplicate account: before=%d after=%d", beforeUsers.Total, afterUsers.Total)
	}
}
