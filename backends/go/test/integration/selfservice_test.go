package integration

import (
	"context"
	"strings"
	"testing"

	"rbac/server/internal/config"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/module/auth"
	"rbac/server/internal/pkg/ctxkit"
)

func TestRegisterAndResetPassword(t *testing.T) {
	freshDB(t)

	// 0. notify 功能开关关闭时，自助发送验证码/注册/找回密码全部返回 40400
	srvNoNotify := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["notify"] = false
	})
	pubOff := newClient(t, srvNoNotify)
	pubOff.fail("POST", "/auth/send-code", map[string]any{
		"purpose": "register", "channel": "email", "target": "off@example.com",
	}, 404, 40400)
	pubOff.fail("POST", "/auth/register", map[string]any{
		"username": "offuser", "password": "Pass1234", "email": "off@example.com", "verifyCode": "123456",
	}, 404, 40400)
	pubOff.fail("POST", "/auth/reset-password", map[string]any{
		"target": "off@example.com", "verifyCode": "123456", "newPassword": "NewPass123",
	}, 404, 40400)

	// 1. 开启 notify 但默认关闭注册 -> 发送注册验证码返回 40001
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["notify"] = true
	})
	pub := newClient(t, srv)
	pub.fail("POST", "/auth/send-code", map[string]any{
		"purpose": "register",
		"channel": "email",
		"target":  "selfreg@example.com",
	}, 400, 40001)

	// 2. 开启 security.register.enabled，并预先创建一个高权限普通角色，验证自助注册绝不擅自授予该角色
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")
	var privRole idResult
	admin.ok("POST", "/system/roles", map[string]any{
		"code": "ops_power", "name": "Ops Power", "sort": 0, "status": 1,
	}, &privRole)
	admin.ok("PUT", "/system/roles/"+privRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1101"},
	}, nil)

	vTrue := "true"
	if err := db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "security.register.enabled").Update("config_value", &vTrue).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		vFalse := "false"
		_ = db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "security.register.enabled").Update("config_value", &vFalse).Error
	})
	srv2, a2 := newServerWithApp(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["notify"] = true
	})
	pub2 := newClient(t, srv2)

	// 3. 发送注册验证码，验证 sys_notify_log 已脱敏（不含明文 OTP），从缓存获取验证码
	pub2.ok("POST", "/auth/send-code", map[string]any{
		"purpose": "register",
		"channel": "email",
		"target":  "selfreg@example.com",
	}, nil)
	regCode, ok := auth.PeekVerifyCodeForTest(context.Background(), a2.Cache, a2.Tenants.DefaultID(), "register", "selfreg@example.com")
	if !ok || len(regCode) != 6 {
		t.Fatalf("expected 6-digit register code in cache, got %q (%v)", regCode, ok)
	}
	var logRec model.NotifyLog
	if err := db.From(ctxkit.SkipTenant(context.Background())).Where("recipient = ?", "selfreg@example.com").Order("created_at DESC, id DESC").First(&logRec).Error; err != nil {
		t.Fatalf("expected notify log: %v", err)
	}
	if logRec.Content == nil || strings.Contains(*logRec.Content, regCode) || !strings.Contains(*logRec.Content, "******") {
		t.Fatalf("expected redacted OTP in sys_notify_log, got %v", logRec.Content)
	}

	// 4. 自助注册并直接返回登录令牌：既不是超管，也不会意外继承 ops_power 角色
	var regTokens struct {
		AccessToken string `json:"accessToken"`
	}
	pub2.ok("POST", "/auth/register", map[string]any{
		"username":   "selfreg_user",
		"password":   "Pass1234",
		"nickname":   "Self User",
		"email":      "selfreg@example.com",
		"verifyCode": regCode,
	}, &regTokens)
	if regTokens.AccessToken == "" {
		t.Fatal("expected accessToken after register")
	}
	uClient := newClient(t, srv2)
	uClient.token = regTokens.AccessToken
	var me struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Roles        []string `json:"roles"`
		IsSuperAdmin bool     `json:"isSuperAdmin"`
	}
	uClient.ok("GET", "/auth/me", nil, &me)
	if me.IsSuperAdmin || len(me.Roles) != 0 {
		t.Fatalf("self-registered user must have no admin/unconfigured roles, got %+v", me)
	}

	// 5. 管理员重置密码置 mustChangePwd=true -> 用户缓存命中 mustChangePwd 后通过找回密码重置 -> Perm 缓存失效，新密码登录不再报 40303
	admin2 := newClient(t, srv2)
	admin2.login("", "admin", "admin123")
	admin2.ok("PUT", "/system/users/"+me.User.ID+"/password", map[string]any{"password": "TempPass1"}, nil)
	uClient.login("", "selfreg_user", "TempPass1")
	uClient.fail("GET", "/auth/me/login-logs", nil, 403, 40303) // 填充 perm 快照缓存（MustChangePwd=true）

	pub2.ok("POST", "/auth/send-code", map[string]any{
		"purpose": "reset_password",
		"channel": "email",
		"target":  "selfreg@example.com",
	}, nil)
	resetCode, ok := auth.PeekVerifyCodeForTest(context.Background(), a2.Cache, a2.Tenants.DefaultID(), "reset_password", "selfreg@example.com")
	if !ok || len(resetCode) != 6 {
		t.Fatalf("expected 6-digit reset code in cache, got %q (%v)", resetCode, ok)
	}

	// 连续输错 5 次验证码应触发 42900 并销毁验证码
	for i := 0; i < 4; i++ {
		pub2.fail("POST", "/auth/reset-password", map[string]any{
			"target": "selfreg@example.com", "verifyCode": "999999", "newPassword": "NewPass5678",
		}, 400, 40000)
	}
	pub2.fail("POST", "/auth/reset-password", map[string]any{
		"target": "selfreg@example.com", "verifyCode": "999999", "newPassword": "NewPass5678",
	}, 429, 42900)
	// 销毁后重新清除冷却并获取新验证码完成重置
	_ = a2.Cache.Del(context.Background(), "auth:vcode:cd:1:reset_password:selfreg@example.com")
	pub2.ok("POST", "/auth/send-code", map[string]any{
		"purpose": "reset_password",
		"channel": "email",
		"target":  "selfreg@example.com",
	}, nil)
	resetCode2, ok := auth.PeekVerifyCodeForTest(context.Background(), a2.Cache, a2.Tenants.DefaultID(), "reset_password", "selfreg@example.com")
	if !ok {
		t.Fatal("expected second reset code in cache")
	}
	pub2.ok("POST", "/auth/reset-password", map[string]any{
		"target":      "selfreg@example.com",
		"verifyCode":  resetCode2,
		"newPassword": "NewPass5678",
	}, nil)

	// 旧密码失效，新密码登录成功且立即脱离 40303（验证 Perm.BumpCurrent 生效）
	pub2.fail("POST", "/auth/login", map[string]any{
		"username": "selfreg_user",
		"password": "TempPass1",
	}, 401, 40103)
	uClient.login("", "selfreg_user", "NewPass5678")
	var myLogs page
	uClient.ok("GET", "/auth/me/login-logs", nil, &myLogs)
}
