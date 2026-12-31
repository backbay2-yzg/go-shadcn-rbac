package integration

import (
	"context"
	"strings"
	"testing"

	"rbac/server/internal/config"
	"rbac/server/internal/module/job"
)

// TestDemoProtectionMode 验证演示保护模式（APP_DEMO_MODE=true）全链路行为：
// - /public/config 返回 demoMode=true
// - 允许登录、刷新令牌、校验密码、登出及所有只读查询接口
// - 拦截受保护与公开写接口并返回 403 / 40305（支持中英文翻译），且不跳过 Auth(40100)/Feature(40400)
// - 多租户开启时仍允许管理员体验租户模拟视角，但视角内写操作同样受 40305 保护
func TestDemoProtectionMode(t *testing.T) {
	freshDB(t)

	// 先在普通模式下建一个测试租户 acme，以便演示模式下验证租户模拟视角
	setupSrv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
	})
	setupAdmin := newClient(t, setupSrv)
	setupAdmin.login("", "admin", "admin123")
	var acme idResult
	setupAdmin.ok("POST", "/tenant/tenants", map[string]any{
		"code":          "acme",
		"name":          "Acme Demo Corp",
		"packageId":     "1",
		"status":        1,
		"adminUsername": "acme_admin",
		"adminPassword": "Password123",
	}, &acme)

	// 创建一个无写权限的只读角色与用户，验证演示模式下 Permission(40300) 仍优先于 DemoGuard(40305)
	var viewerRole idResult
	setupAdmin.ok("POST", "/system/roles", map[string]any{
		"code": "viewer", "name": "只读访客", "status": 1,
	}, &viewerRole)
	setupAdmin.ok("PUT", "/system/roles/"+viewerRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1100"},
	}, nil)
	setupAdmin.ok("POST", "/system/users", map[string]any{
		"username": "viewer", "password": "Password123", "nickname": "Viewer", "deptId": "101", "status": 1,
		"roleIds": []string{viewerRole.ID},
	}, nil)

	// 启动开启演示保护模式的真实 HTTP 服务
	srv, demoApp := newServerWithApp(t, func(cfg *config.Config) {
		cfg.App.DemoMode = true
		cfg.Tenant.Enabled = true
		cfg.Features["notify"] = true
		cfg.Features["job"] = true
	})

	// 定时任务调度器在演示模式下自动跳过，不发起后台 DB 轮询
	waitJobs := job.StartScheduler(context.Background(), demoApp)
	waitJobs()

	anon := newClient(t, srv)

	// 1. /health 与 /public/config 正常返回，且 demoMode=true
	anon.ok("GET", "/health", nil, nil)
	var pc struct {
		DemoMode      bool     `json:"demoMode"`
		TenantEnabled bool     `json:"tenantEnabled"`
		Features      []string `json:"features"`
	}
	anon.ok("GET", "/public/config", nil, &pc)
	if !pc.DemoMode || !pc.TenantEnabled {
		t.Fatalf("expected demoMode=true and tenantEnabled=true, got %+v", pc)
	}

	// 2. 未登录调用受保护写接口仍先触发 40100（Auth 优先于 DemoGuard）
	anon.fail("DELETE", "/system/users/1", nil, 401, 40100)

	// 2b. 缺少写权限的用户仍先触发 40300（Permission 优先于 DemoGuard）
	viewer := newClient(t, srv)
	viewer.login("", "viewer", "Password123")
	viewer.ok("GET", "/system/users", nil, nil)
	viewer.fail("POST", "/system/users", map[string]any{
		"username": "blocked", "password": "Password123", "nickname": "B", "status": 1,
	}, 403, 40300)
	viewer.ok("POST", "/auth/logout", nil, nil)

	// 3. 公开写接口（如自助注册）受 DemoGuard 拦截返回 40305
	anon.fail("POST", "/auth/register", map[string]any{
		"username": "newbie", "password": "Password123", "email": "a@b.com", "code": "123456",
	}, 403, 40305)

	// 4. 管理员可正常登录、查菜单/用户/角色/定时任务、校验锁屏密码与刷新令牌
	admin := newClient(t, srv)
	tp := admin.login("", "admin", "admin123")
	admin.me()
	admin.ok("GET", "/system/users", nil, nil)
	admin.ok("GET", "/monitor/jobs", nil, nil)
	admin.ok("POST", "/auth/verify-password", map[string]string{"password": "admin123"}, nil)

	var refreshed tokenPair
	anon.ok("POST", "/auth/refresh", map[string]string{"refreshToken": tp.RefreshToken}, &refreshed)
	admin.token = refreshed.AccessToken

	// 5. 所有写操作（新建/修改/删除/改密/触发任务/踢会话）被拦截返回 403 / 40305
	envZH := admin.fail("POST", "/system/roles", map[string]any{
		"code": "hacker", "name": "Hacker", "status": 1,
	}, 403, 40305)
	if !strings.Contains(envZH.Message, "演示模式") {
		t.Fatalf("expected Chinese demo mode message, got %q", envZH.Message)
	}

	admin.locale = "en-US"
	envEN := admin.fail("PUT", "/auth/password", map[string]any{
		"oldPassword": "admin123", "newPassword": "NewPassword123",
	}, 403, 40305)
	if !strings.Contains(strings.ToLower(envEN.Message), "demo mode") {
		t.Fatalf("expected English demo mode message, got %q", envEN.Message)
	}
	admin.fail("POST", "/monitor/jobs/1/run", nil, 403, 40305)
	admin.fail("DELETE", "/system/users/1", nil, 403, 40305)

	// 6. 租户模拟视角允许进入并只读浏览，但视角内写操作仍被 40305 拦截
	var imp tokenPair
	admin.ok("POST", "/tenant/tenants/"+acme.ID+"/impersonate", nil, &imp)
	impClient := newClient(t, srv)
	impClient.token = imp.AccessToken
	impMe := impClient.me()
	if impMe.Tenant.Code != "acme" {
		t.Fatalf("expected impersonated tenant acme, got %+v", impMe.Tenant)
	}
	impClient.ok("GET", "/system/users", nil, nil)
	impClient.fail("POST", "/system/roles", map[string]any{
		"code": "tmp", "name": "Tmp", "status": 1,
	}, 403, 40305)

	// 7. 退出登录允许执行
	impClient.ok("POST", "/auth/logout", nil, nil)
	admin.ok("POST", "/auth/logout", nil, nil)
}
