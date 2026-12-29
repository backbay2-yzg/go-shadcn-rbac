package integration

import (
	"slices"
	"testing"
	"time"
)

// TestSingleTenant 多租户关闭：认证、RBAC、数据权限、会话、日志。
func TestSingleTenant(t *testing.T) {
	srv := newServer(t, false)
	anon := newClient(t, srv)

	anon.ok("GET", "/health", nil, nil)
	var pc struct {
		TenantEnabled bool `json:"tenantEnabled"`
	}
	anon.ok("GET", "/public/config", nil, &pc)
	if pc.TenantEnabled {
		t.Fatal("tenant should be disabled")
	}
	var rr struct {
		Matched bool   `json:"matched"`
		Source  string `json:"source"`
	}
	anon.ok("GET", "/public/tenant/resolve?host=acme.app.test", nil, &rr)
	if rr.Matched || rr.Source != "disabled" {
		t.Fatalf("resolve when disabled: %+v", rr)
	}

	// 认证
	anon.fail("GET", "/system/users", nil, 401, 40100)
	anon.fail("POST", "/auth/login", map[string]string{"username": "admin", "password": "wrong"}, 401, 40103)
	env := anon.fail("POST", "/auth/login", map[string]string{"username": ""}, 400, 40000)
	if len(env.Errors) == 0 {
		t.Fatal("validation error should contain field errors")
	}

	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")
	me := admin.me()
	if !me.IsSuperAdmin || !slices.Equal(me.Permissions, []string{"*"}) || !me.Tenant.IsPlatform {
		t.Fatalf("admin me: %+v", me)
	}
	var menus []node
	admin.ok("GET", "/auth/menus", nil, &menus)
	ts := titles(menus)
	if !slices.Contains(ts, "系统管理") || !slices.Contains(ts, "菜单管理") || slices.Contains(ts, "租户管理") {
		t.Fatalf("admin menus: %v", ts)
	}
	// 多租户关闭时租户接口不可用
	admin.fail("GET", "/tenant/tenants", nil, 404, 40400)
	admin.fail("GET", "/no-such-api", nil, 404, 40400)

	// 参数校验
	admin.fail("POST", "/system/users", map[string]any{}, 400, 40000)

	// 角色 + 权限
	var role idResult
	admin.ok("POST", "/system/roles", map[string]any{"code": "auditor", "name": "审计员", "status": 1}, &role)
	admin.fail("POST", "/system/roles", map[string]any{"code": "auditor", "name": "重复", "status": 1}, 409, 40900)
	admin.fail("POST", "/system/roles", map[string]any{"code": "super_admin", "name": "x", "status": 1}, 400, 40000)
	admin.ok("PUT", "/system/roles/"+role.ID+"/permissions", map[string]any{"permissionIds": []string{"1100", "1101", "1400"}}, nil)
	var granted []string
	admin.ok("GET", "/system/roles/"+role.ID+"/permissions", nil, &granted)
	if len(granted) != 3 {
		t.Fatalf("granted: %v", granted)
	}

	// 用户
	var alice idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "alice", "password": "alice123", "nickname": "Alice", "deptId": "101", "status": 1, "roleIds": []string{role.ID},
	}, &alice)
	admin.fail("POST", "/system/users", map[string]any{
		"username": "alice", "password": "alice123", "nickname": "A2", "status": 1, "roleIds": []string{},
	}, 409, 40900)
	// 非超级管理员不能被授予超级管理员角色（此处 admin 是超级管理员，允许；改由 alice 场景验证越权）

	ac := newClient(t, srv)
	aliceTokens := ac.login("", "alice", "alice123")
	am := ac.me()
	if am.IsSuperAdmin || !slices.Contains(am.Permissions, "system:user:list") || slices.Contains(am.Permissions, "system:user:create") {
		t.Fatalf("alice me: %+v", am)
	}
	// 菜单自动补齐上级目录
	var aMenus []node
	ac.ok("GET", "/auth/menus", nil, &aMenus)
	if at := titles(aMenus); !slices.Contains(at, "系统管理") || !slices.Contains(at, "用户管理") || slices.Contains(at, "角色管理") {
		t.Fatalf("alice menus: %v", at)
	}
	ac.fail("POST", "/system/users", map[string]any{"username": "bob", "password": "bob123", "nickname": "b", "status": 1}, 403, 40300)
	ac.fail("GET", "/system/roles", nil, 403, 40300)

	// 数据权限：默认 self -> 只能看到自己
	var p page
	ac.ok("GET", "/system/users", nil, &p)
	if p.Total != 1 {
		t.Fatalf("self scope: total=%d", p.Total)
	}
	ac.fail("GET", "/system/users/1", nil, 404, 40400) // 有详情权限，但 admin 不在 self 数据范围内
	// dept_and_child：研发部只有 alice
	admin.ok("PUT", "/system/roles/"+role.ID+"/data-scope", map[string]any{"dataScope": "dept_and_child", "deptIds": []string{}}, nil)
	ac.ok("GET", "/system/users", nil, &p)
	if p.Total != 1 {
		t.Fatalf("dept_and_child scope: total=%d", p.Total)
	}
	// custom：总公司 -> 可见 admin
	admin.ok("PUT", "/system/roles/"+role.ID+"/data-scope", map[string]any{"dataScope": "custom", "deptIds": []string{"100"}}, nil)
	ac.ok("GET", "/system/users", nil, &p)
	if p.Total != 1 {
		t.Fatalf("custom scope: total=%d", p.Total)
	}
	admin.ok("PUT", "/system/roles/"+role.ID+"/data-scope", map[string]any{"dataScope": "all", "deptIds": []string{}}, nil)
	ac.ok("GET", "/system/users", nil, &p)
	if p.Total < 2 {
		t.Fatalf("all scope: total=%d", p.Total)
	}

	// 刷新令牌轮换
	var next tokenPair
	anon.ok("POST", "/auth/refresh", map[string]string{"refreshToken": aliceTokens.RefreshToken}, &next)
	anon.fail("POST", "/auth/refresh", map[string]string{"refreshToken": aliceTokens.RefreshToken}, 401, 40102)
	ac.token = next.AccessToken
	ac.me()

	// 登出后访问令牌立即失效
	ac.ok("POST", "/auth/logout", nil, nil)
	ac.fail("GET", "/auth/me", nil, 401, 40102)

	// 停用用户后无法登录
	admin.ok("PUT", "/system/users/"+alice.ID+"/status", map[string]any{"status": 2}, nil)
	anon.fail("POST", "/auth/login", map[string]string{"username": "alice", "password": "alice123"}, 403, 40302)
	admin.fail("PUT", "/system/users/"+me.User.ID+"/status", map[string]any{"status": 2}, 400, 40001)

	// 部门：ancestors 维护与删除约束
	var d1, d2 idResult
	admin.ok("POST", "/system/depts", map[string]any{"parentId": "101", "name": "前端组", "status": 1}, &d1)
	admin.ok("POST", "/system/depts", map[string]any{"parentId": d1.ID, "name": "组件小队", "status": 1}, &d2)
	admin.fail("PUT", "/system/depts/"+d1.ID, map[string]any{"parentId": d2.ID, "name": "前端组", "status": 1}, 400, 40000)
	admin.ok("PUT", "/system/depts/"+d1.ID, map[string]any{"parentId": "102", "name": "前端组", "status": 1}, nil)
	admin.fail("DELETE", "/system/depts/"+d1.ID, nil, 400, 40001)
	admin.ok("DELETE", "/system/depts/"+d2.ID, nil, nil)
	admin.ok("DELETE", "/system/depts/"+d1.ID, nil, nil)

	// 字典
	var opts []map[string]string
	admin.ok("GET", "/system/dicts/sys_common_status", nil, &opts)
	if len(opts) != 2 {
		t.Fatalf("dict options: %v", opts)
	}

	// 菜单管理：按钮必须挂在菜单下
	admin.fail("POST", "/system/permissions", map[string]any{"parentId": "1000", "type": "button", "title": "x", "code": "x:y:z", "status": 1}, 400, 40000)

	// 日志（操作日志为异步写入）
	time.Sleep(300 * time.Millisecond)
	admin.ok("GET", "/monitor/operation-logs", nil, &p)
	if p.Total == 0 {
		t.Fatal("operation logs should not be empty")
	}
	admin.ok("GET", "/monitor/login-logs?status=2", nil, &p)
	if p.Total == 0 {
		t.Fatal("failed login logs should not be empty")
	}
	admin.ok("GET", "/monitor/online-sessions", nil, &p)
	if p.Total == 0 {
		t.Fatal("online sessions should not be empty")
	}
}

// TestMultiTenant 多租户开启：套餐、租户初始化、识别、隔离、套餐收缩、停用。
func TestMultiTenant(t *testing.T) {
	srv := newServer(t, true)
	anon := newClient(t, srv)

	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")
	var menus []node
	admin.ok("GET", "/auth/menus", nil, &menus)
	if !slices.Contains(titles(menus), "租户管理") {
		t.Fatalf("platform admin should see tenant menus: %v", titles(menus))
	}

	// 套餐不能包含平台专属权限
	admin.fail("POST", "/tenant/packages", map[string]any{"name": "非法套餐", "status": 1, "permissionIds": []string{"1300"}}, 400, 40000)
	var pkg idResult
	admin.ok("POST", "/tenant/packages", map[string]any{
		"name": "基础套餐", "status": 1, "permissionIds": []string{"1000", "1100", "1101", "1102", "1103", "1400"},
	}, &pkg)

	// 创建租户
	admin.fail("POST", "/tenant/tenants", map[string]any{
		"code": "platform", "name": "x", "packageId": pkg.ID, "status": 1, "adminUsername": "boss", "adminPassword": "boss123",
	}, 400, 40000)
	var acme idResult
	admin.ok("POST", "/tenant/tenants", map[string]any{
		"code": "acme", "name": "ACME 公司", "packageId": pkg.ID, "status": 1, "adminUsername": "boss", "adminPassword": "boss123",
	}, &acme)

	// 识别
	var rr struct {
		Matched    bool   `json:"matched"`
		Source     string `json:"source"`
		TenantCode string `json:"tenantCode"`
	}
	anon.ok("GET", "/public/tenant/resolve?host=acme.app.test:5173", nil, &rr)
	if !rr.Matched || rr.Source != "subdomain" || rr.TenantCode != "acme" {
		t.Fatalf("resolve subdomain: %+v", rr)
	}
	anon.ok("GET", "/public/tenant/resolve?code=acme", nil, &rr)
	if !rr.Matched || rr.Source != "code" {
		t.Fatalf("resolve code: %+v", rr)
	}
	anon.ok("GET", "/public/tenant/resolve?host=nope.app.test&code=nope", nil, &rr)
	if rr.Matched {
		t.Fatalf("resolve unknown: %+v", rr)
	}

	// 租户管理员登录：权限 = 套餐
	anon.fail("POST", "/auth/login", map[string]string{"tenantCode": "nope", "username": "boss", "password": "boss123"}, 401, 40103)
	anon.fail("POST", "/auth/login", map[string]string{"username": "boss", "password": "boss123"}, 401, 40103) // 平台租户无此用户
	boss := newClient(t, srv)
	boss.login("acme", "boss", "boss123")
	bm := boss.me()
	if bm.Tenant.Code != "acme" || bm.IsSuperAdmin || !slices.Contains(bm.Roles, "tenant_admin") {
		t.Fatalf("boss me: %+v", bm)
	}
	if !slices.Contains(bm.Permissions, "system:user:create") || slices.Contains(bm.Permissions, "system:menu:list") ||
		slices.Contains(bm.Permissions, "tenant:tenant:list") || slices.Contains(bm.Permissions, "system:role:list") {
		t.Fatalf("boss permissions: %v", bm.Permissions)
	}
	var assignable []node
	boss.ok("GET", "/system/permissions/options", nil, &assignable)
	if n := len(flatten(assignable)); n != 6 {
		t.Fatalf("assignable permissions = %d, want 6", n)
	}

	// 隔离
	var p page
	boss.ok("GET", "/system/users", nil, &p)
	if p.Total != 1 {
		t.Fatalf("tenant users total=%d, want 1", p.Total)
	}
	boss.fail("GET", "/system/users/1", nil, 404, 40400) // 平台管理员不可见
	boss.fail("GET", "/tenant/tenants", nil, 403, 40300)
	var depts []node
	boss.ok("GET", "/system/depts", nil, &depts)
	if len(flatten(depts)) != 1 {
		t.Fatalf("tenant depts: %v", titles(depts))
	}
	var staff idResult
	boss.ok("POST", "/system/users", map[string]any{"username": "alice", "password": "alice123", "nickname": "ACME Alice", "status": 1, "roleIds": []string{}}, &staff)

	// 套餐收缩后权限即时生效
	admin.ok("PUT", "/tenant/packages/"+pkg.ID, map[string]any{
		"name": "基础套餐", "status": 1, "permissionIds": []string{"1000", "1100", "1101", "1400"},
	}, nil)
	if slices.Contains(boss.me().Permissions, "system:user:create") {
		t.Fatal("permission should be revoked after package shrink")
	}
	boss.fail("POST", "/system/users", map[string]any{"username": "x1", "password": "x12345", "nickname": "x", "status": 1}, 403, 40300)

	// 停用租户
	admin.ok("PUT", "/tenant/tenants/"+acme.ID, map[string]any{"name": "ACME 公司", "packageId": pkg.ID, "status": 2}, nil)
	boss.fail("GET", "/auth/me", nil, 403, 40301)
	anon.fail("POST", "/auth/login", map[string]string{"tenantCode": "acme", "username": "boss", "password": "boss123"}, 401, 40103)

	// 平台租户保护
	admin.fail("DELETE", "/tenant/tenants/1", nil, 400, 40001)
	admin.fail("DELETE", "/tenant/packages/"+pkg.ID, nil, 400, 40001)
}
