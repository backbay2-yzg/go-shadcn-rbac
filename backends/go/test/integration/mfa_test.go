package integration

import (
	"testing"
	"time"

	"rbac/server/internal/config"
	"rbac/server/internal/pkg/totp"
)

func TestMFATOTP(t *testing.T) {
	freshDB(t)

	// 1. 默认关闭返回 40400
	srvOff := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
	})
	cOff := newClient(t, srvOff)
	cOff.login("", "admin", "admin123")
	cOff.fail("GET", "/auth/me/mfa", nil, 404, 40400)

	// 2. 开启 mfa 模块
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["mfa"] = true
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 创建一个强制要求 MFA 的角色（附带 system:user:list 权限以验证 MFAGuard 40304）并分配给测试用户（dept=101）
	var roleID idResult
	admin.ok("POST", "/system/roles", map[string]any{
		"code": "sec_auditor", "name": "Security Auditor", "status": 1, "requireMfa": true,
	}, &roleID)
	admin.ok("PUT", "/system/roles/"+roleID.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100"},
	}, nil)
	var uID idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "mfauser", "password": "Password1", "nickname": "MFA User",
		"deptId": "101", "status": 1, "roleIds": []string{roleID.ID},
	}, &uID)

	uClient := newClient(t, srv)
	var loginRes struct {
		AccessToken      string `json:"accessToken"`
		MFASetupRequired bool   `json:"mfaSetupRequired"`
	}
	uClient.ok("POST", "/auth/login", map[string]any{"username": "mfauser", "password": "Password1"}, &loginRes)
	if !loginRes.MFASetupRequired || loginRes.AccessToken == "" {
		t.Fatalf("expected mfaSetupRequired=true on login, got %+v", loginRes)
	}
	uClient.token = loginRes.AccessToken
	var meBefore struct {
		User struct {
			MFASetupRequired bool `json:"mfaSetupRequired"`
		} `json:"user"`
	}
	uClient.ok("GET", "/auth/me", nil, &meBefore)
	if !meBefore.User.MFASetupRequired {
		t.Fatal("expected /auth/me mfaSetupRequired=true before binding MFA")
	}
	// MFAGuard (40304) 拦截非白名单业务接口
	uClient.fail("GET", "/system/users", nil, 403, 40304)

	var status struct {
		Enabled        bool `json:"enabled"`
		RequiredByRole bool `json:"requiredByRole"`
	}
	uClient.ok("GET", "/auth/me/mfa", nil, &status)
	if status.Enabled || !status.RequiredByRole {
		t.Fatalf("expected enabled=false requiredByRole=true, got %+v", status)
	}

	// 3. Setup -> 用真实 RFC 6238 TOTP 验证码启用 MFA -> 获取 8 个恢复码，同时立即解除 40304
	var setup struct {
		Secret     string `json:"secret"`
		OTPAuthURI string `json:"otpauthUri"`
	}
	uClient.ok("POST", "/auth/me/mfa/setup", nil, &setup)
	code, err := totp.CodeAt(setup.Secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	var enabledRes struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	uClient.ok("POST", "/auth/me/mfa/enable", map[string]any{"code": code}, &enabledRes)
	if len(enabledRes.RecoveryCodes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %d", len(enabledRes.RecoveryCodes))
	}
	// 启用后立即解锁业务接口，且已开启 MFA 时禁止免旧码重复 setup / enable
	uClient.ok("GET", "/system/users", nil, nil)
	uClient.fail("POST", "/auth/me/mfa/setup", nil, 400, 40001)
	uClient.fail("POST", "/auth/me/mfa/enable", map[string]any{"code": code}, 400, 40001)

	// 4. 重新登录返回 mfaRequired=true 与 mfaToken（不直接签发 accessToken）
	pub := newClient(t, srv)
	var challenge struct {
		AccessToken string `json:"accessToken"`
		MFARequired bool   `json:"mfaRequired"`
		MFAToken    string `json:"mfaToken"`
	}
	pub.ok("POST", "/auth/login", map[string]any{
		"username": "mfauser", "password": "Password1",
	}, &challenge)
	if !challenge.MFARequired || challenge.MFAToken == "" || challenge.AccessToken != "" {
		t.Fatalf("expected MFA challenge, got %+v", challenge)
	}

	// 重放刚用于启用的同一时间步 TOTP 码应被防重放拦截
	pub.fail("POST", "/auth/mfa/verify", map[string]any{
		"mfaToken": challenge.MFAToken, "code": code,
	}, 400, 40000)

	// 使用一次性恢复码通过二次校验
	var verified struct {
		AccessToken string `json:"accessToken"`
	}
	pub.ok("POST", "/auth/mfa/verify", map[string]any{
		"mfaToken": challenge.MFAToken, "code": enabledRes.RecoveryCodes[0],
	}, &verified)
	if verified.AccessToken == "" {
		t.Fatal("expected accessToken after MFA verify")
	}

	// 同一恢复码不可二次复用，且连续 5 次错误验证码锁定挑战令牌（42900）
	var ch2 struct {
		MFAToken string `json:"mfaToken"`
	}
	pub.ok("POST", "/auth/login", map[string]any{
		"username": "mfauser", "password": "Password1",
	}, &ch2)
	for i := 0; i < 4; i++ {
		pub.fail("POST", "/auth/mfa/verify", map[string]any{
			"mfaToken": ch2.MFAToken, "code": enabledRes.RecoveryCodes[0],
		}, 400, 40000)
	}
	pub.fail("POST", "/auth/mfa/verify", map[string]any{
		"mfaToken": ch2.MFAToken, "code": enabledRes.RecoveryCodes[0],
	}, 429, 42900)
	// 挑战令牌已作废，即便传有效恢复码也必须重新登录
	pub.fail("POST", "/auth/mfa/verify", map[string]any{
		"mfaToken": ch2.MFAToken, "code": enabledRes.RecoveryCodes[1],
	}, 401, 40105)

	// 5. 角色强制 MFA 时不允许用户自行关闭
	uClient.token = verified.AccessToken
	uClient.fail("POST", "/auth/me/mfa/disable", map[string]any{"code": enabledRes.RecoveryCodes[1]}, 400, 40001)

	// 6. 越权校验：仅具 dept=102 范围且拥有 system:user:resetMfa 的管理员不能重置 dept=101 用户或 super_admin 的 MFA
	var resetRole idResult
	admin.ok("POST", "/system/roles", map[string]any{"code": "mfa_resetter", "name": "MFA Resetter", "status": 1}, &resetRole)
	admin.ok("PUT", "/system/roles/"+resetRole.ID+"/permissions", map[string]any{"permissionIds": []string{"1000", "1100", "1109"}}, nil)
	admin.ok("PUT", "/system/roles/"+resetRole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, nil)
	var deptMgr idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "deptmgr", "password": "Password1", "nickname": "Dept Mgr",
		"deptId": "102", "status": 1, "roleIds": []string{resetRole.ID},
	}, &deptMgr)
	mgrCli := newClient(t, srv)
	mgrCli.login("", "deptmgr", "Password1")
	// mfauser 在 dept 101（数据范围外） -> 40400
	mgrCli.fail("POST", "/system/users/"+uID.ID+"/mfa/reset", nil, 404, 40400)
	// 赋予 all 数据范围后仍不能重置 super_admin (id=1) -> 40300
	admin.ok("PUT", "/system/roles/"+resetRole.ID+"/data-scope", map[string]any{"dataScope": "all"}, nil)
	mgrCli.fail("POST", "/system/users/1/mfa/reset", nil, 403, 40300)

	// 7. 禁止重置自己的 MFA；超级管理员重置他人 MFA -> 再次密码登录直接成功
	admin.fail("POST", "/system/users/1/mfa/reset", nil, 400, 40001)
	admin.ok("POST", "/system/users/"+uID.ID+"/mfa/reset", nil, nil)
	pub.login("", "mfauser", "Password1")
}

// TestMFAHardeningAndImpersonation 验证跨 mfaToken 按用户累计锁定，以及平台视角切换豁免 MFAGuard 且禁止修改目标用户 MFA（跨刷新持久）。
func TestMFAHardeningAndImpersonation(t *testing.T) {
	freshDB(t)
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
		cfg.Features["mfa"] = true
	})
	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 创建租户并把 tenant_admin 设为 requireMfa=true
	var tenID idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "mfacorp", "name": "MFA Corp", "packageId": "1", "status": 1,
		"adminUsername": "madmin", "adminPassword": "Password1",
	}, &tenID)

	tAdmin := newClient(t, srv)
	tAdmin.login("mfacorp", "madmin", "Password1")
	var rolesResp struct {
		Items []struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		} `json:"items"`
	}
	tAdmin.ok("GET", "/system/roles", nil, &rolesResp)
	var taRoleID string
	for _, r := range rolesResp.Items {
		if r.Code == "tenant_admin" {
			taRoleID = r.ID
		}
	}
	tAdmin.ok("PUT", "/system/roles/"+taRoleID, map[string]any{
		"code": "tenant_admin", "name": "租户管理员", "status": 1, "requireMfa": true,
	}, nil)

	// 1. 租户管理员本人未绑定 MFA 时被 MFAGuard (40304) 拦截，且 /auth/me 返回 impersonated 省略/false
	var normalMe struct {
		Impersonated bool `json:"impersonated"`
	}
	tAdmin.ok("GET", "/auth/me", nil, &normalMe)
	if normalMe.Impersonated {
		t.Fatal("normal session /auth/me must not set impersonated=true")
	}
	tAdmin.fail("GET", "/system/users", nil, 403, 40304)

	// 2. 平台管理员切换视角进入 mfacorp：豁免 MFAGuard（可正常访问业务接口），但禁止操作 MFA 设置，且刷新后仍保持模拟态
	var impRes struct {
		AccessToken      string `json:"accessToken"`
		RefreshToken     string `json:"refreshToken"`
		MFASetupRequired bool   `json:"mfaSetupRequired"`
	}
	plat.ok("POST", "/tenant/tenants/"+tenID.ID+"/impersonate", nil, &impRes)
	if impRes.MFASetupRequired {
		t.Fatal("impersonated token must not require MFA setup")
	}
	imp := newClient(t, srv)
	imp.token = impRes.AccessToken
	var impMe struct {
		User struct {
			MFASetupRequired bool `json:"mfaSetupRequired"`
		} `json:"user"`
		Impersonated bool `json:"impersonated"`
	}
	imp.ok("GET", "/auth/me", nil, &impMe)
	if impMe.User.MFASetupRequired {
		t.Fatal("impersonated /auth/me must have mfaSetupRequired=false")
	}
	if !impMe.Impersonated {
		t.Fatal("impersonated /auth/me must return impersonated=true")
	}
	imp.ok("GET", "/system/users", nil, nil)
	imp.fail("POST", "/auth/me/mfa/setup", nil, 403, 40300)
	imp.fail("POST", "/auth/me/mfa/enable", map[string]any{"code": "123456"}, 403, 40300)
	imp.fail("POST", "/auth/me/mfa/disable", map[string]any{"code": "123456"}, 403, 40300)

	// 刷新模拟会话令牌后仍保持 Impersonated 豁免、/auth/me impersonated=true 与禁止 MFA 变更
	var refreshed tokenPair
	newClient(t, srv).ok("POST", "/auth/refresh", map[string]any{"refreshToken": impRes.RefreshToken}, &refreshed)
	imp.token = refreshed.AccessToken
	var impMeAfterRefresh struct {
		Impersonated bool `json:"impersonated"`
	}
	imp.ok("GET", "/auth/me", nil, &impMeAfterRefresh)
	if !impMeAfterRefresh.Impersonated {
		t.Fatal("refreshed impersonated /auth/me must keep impersonated=true")
	}
	imp.ok("GET", "/system/users", nil, nil)
	imp.fail("POST", "/auth/me/mfa/setup", nil, 403, 40300)

	// 3. 跨 mfaToken 累计按用户维度锁定（3 次 on tokA + 2 次 on tokB -> 42900，再拿新 tokC 直接 42900）
	var setup struct {
		Secret string `json:"secret"`
	}
	tAdmin.ok("POST", "/auth/me/mfa/setup", nil, &setup)
	code, err := totp.CodeAt(setup.Secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	tAdmin.ok("POST", "/auth/me/mfa/enable", map[string]any{"code": code}, nil)

	pub := newClient(t, srv)
	getTok := func() string {
		var ch struct {
			MFAToken string `json:"mfaToken"`
		}
		pub.ok("POST", "/auth/login", map[string]any{
			"tenantCode": "mfacorp", "username": "madmin", "password": "Password1",
		}, &ch)
		return ch.MFAToken
	}
	tokA := getTok()
	for i := 0; i < 3; i++ {
		pub.fail("POST", "/auth/mfa/verify", map[string]any{"mfaToken": tokA, "code": "000000"}, 400, 40000)
	}
	tokB := getTok()
	pub.fail("POST", "/auth/mfa/verify", map[string]any{"mfaToken": tokB, "code": "000000"}, 400, 40000)
	// 第 5 次累计失败触发按用户维度锁定 (42900)
	pub.fail("POST", "/auth/mfa/verify", map[string]any{"mfaToken": tokB, "code": "000000"}, 429, 42900)
	// 换发新 mfaToken (tokC) 依然被按用户锁定拦截 (42900)
	tokC := getTok()
	pub.fail("POST", "/auth/mfa/verify", map[string]any{"mfaToken": tokC, "code": "000000"}, 429, 42900)
}
