package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"rbac/server/internal/config"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/captcha"
)

// TestSingleTenant 多租户关闭：认证、RBAC、数据权限、会话、日志。
func TestSingleTenant(t *testing.T) {
	freshDB(t)
	srv := newServer(t, false)
	anon := newClient(t, srv)

	anon.ok("GET", "/health", nil, nil)
	var pc struct {
		TenantEnabled bool     `json:"tenantEnabled"`
		Features      []string `json:"features"`
	}
	anon.ok("GET", "/public/config", nil, &pc)
	if pc.TenantEnabled || pc.Features == nil || len(pc.Features) != 0 {
		t.Fatalf("public config when disabled: %+v", pc)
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

	// 菜单管理：按钮必须挂在菜单下；未知功能开关默认关闭（fail-closed）
	admin.fail("POST", "/system/permissions", map[string]any{"parentId": "1000", "type": "button", "title": "x", "code": "x:y:z", "status": 1}, 400, 40000)
	var gatedMenu idResult
	admin.ok("POST", "/system/permissions", map[string]any{
		"parentId": "1000", "type": "menu", "title": "未知开关菜单", "code": "system:unknown:list",
		"path": "/system/unknown", "feature": "unknown_feature", "status": 1,
	}, &gatedMenu)
	var checkMenus []node
	admin.ok("GET", "/auth/menus", nil, &checkMenus)
	if slices.Contains(titles(checkMenus), "未知开关菜单") {
		t.Fatal("menu with unknown feature must be filtered out (fail-closed)")
	}
	admin.ok("DELETE", "/system/permissions/"+gatedMenu.ID, nil, nil)

	// 日志（操作日志为异步写入，轮询等待而非固定 Sleep）
	pollUntil(t, 3*time.Second, func() bool {
		admin.ok("GET", "/monitor/operation-logs", nil, &p)
		return p.Total > 0
	})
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
	freshDB(t)
	srv := newServer(t, true)
	anon := newClient(t, srv)

	var pc struct {
		TenantEnabled bool     `json:"tenantEnabled"`
		Features      []string `json:"features"`
	}
	anon.ok("GET", "/public/config", nil, &pc)
	if !pc.TenantEnabled || !slices.Equal(pc.Features, []string{"tenant"}) {
		t.Fatalf("multi-tenant public config: %+v", pc)
	}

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

	// 停用租户：既有会话立即被吊销（40102），且重新登录被拒；即便随后重新启用租户，旧令牌仍不可复用
	admin.ok("PUT", "/tenant/tenants/"+acme.ID, map[string]any{"name": "ACME 公司", "packageId": pkg.ID, "status": 2}, nil)
	boss.fail("GET", "/auth/me", nil, 401, 40102)
	anon.fail("POST", "/auth/login", map[string]string{"tenantCode": "acme", "username": "boss", "password": "boss123"}, 401, 40103)
	// 重新启用后旧令牌依然失效；重新登录签发新令牌，再将数据库中的 expire_at 置为过期可验证 TenantGuard 返回 40301
	admin.ok("PUT", "/tenant/tenants/"+acme.ID, map[string]any{"name": "ACME 公司", "packageId": pkg.ID, "status": 1}, nil)
	boss.fail("GET", "/auth/me", nil, 401, 40102)
	boss.login("acme", "boss", "boss123")
	past := time.Now().UTC().Add(-time.Minute)
	if err := db.Raw().Model(&model.Tenant{}).Where("id = ?", acme.ID).Update("expire_at", past).Error; err != nil {
		t.Fatal(err)
	}
	// 起一个新 server 实例清除内存租户缓存，验证未吊销会话命中自然到期租户时由 TenantGuard 返回 40301
	srvExp := newServer(t, true)
	bossExp := newClient(t, srvExp)
	bossExp.token = boss.token
	bossExp.fail("GET", "/auth/me", nil, 403, 40301)

	// 平台租户保护
	admin.fail("DELETE", "/tenant/tenants/1", nil, 400, 40001)
	admin.fail("DELETE", "/tenant/packages/"+pkg.ID, nil, 400, 40001)
}

// TestFeatureFlags 功能开关通用化：/public/config 暴露已启用开关、devtools 仅 dev 可开、tenant.enabled 唯一真相。
func TestFeatureFlags(t *testing.T) {
	freshDB(t)
	type pubCfg struct {
		TenantEnabled bool     `json:"tenantEnabled"`
		Features      []string `json:"features"`
	}

	// dev 环境显式开启 devtools + notice，关闭 job
	devSrv := newServerWith(t, func(cfg *config.Config) {
		cfg.App.Env = "dev"
		cfg.Tenant.Enabled = false
		cfg.Features = map[string]bool{
			"devtools": true,
			"notice":   true,
			"job":      false,
			"tenant":   true, // 应被忽略，以 tenant.enabled 为准
		}
	})
	devAnon := newClient(t, devSrv)
	var devPC pubCfg
	devAnon.ok("GET", "/public/config", nil, &devPC)
	if devPC.TenantEnabled || !slices.Equal(devPC.Features, []string{"devtools", "notice"}) {
		t.Fatalf("dev public config = %+v, want tenantEnabled=false features=[devtools notice]", devPC)
	}
	devAnon.fail("GET", "/tenant/tenants", nil, 404, 40400)

	// prod 环境即使配置了 devtools=true 也必须强制关闭
	prodSrv := newServerWith(t, func(cfg *config.Config) {
		cfg.App.Env = "prod"
		cfg.Tenant.Enabled = true
		cfg.Features = map[string]bool{
			"devtools": true,
			"notice":   true,
		}
	})
	prodAnon := newClient(t, prodSrv)
	var prodPC pubCfg
	prodAnon.ok("GET", "/public/config", nil, &prodPC)
	if !prodPC.TenantEnabled || !slices.Equal(prodPC.Features, []string{"notice", "tenant"}) {
		t.Fatalf("prod public config = %+v, want tenantEnabled=true features=[notice tenant]", prodPC)
	}
}

// TestI18n 验证前后端 i18n 基础设施：Accept-Language 错误/校验消息本地化、菜单/字典 i18nKey、用户语言/时区偏好、国际电话校验。
func TestI18n(t *testing.T) {
	freshDB(t)
	srv := newServer(t, false)

	// 1. PublicConfig 返回默认语言与支持语言列表
	anon := newClient(t, srv)
	var pc struct {
		DefaultLocale    string   `json:"defaultLocale"`
		SupportedLocales []string `json:"supportedLocales"`
	}
	anon.ok("GET", "/public/config", nil, &pc)
	if pc.DefaultLocale != "zh-CN" || !slices.Equal(pc.SupportedLocales, []string{"zh-CN", "en-US"}) {
		t.Fatalf("public config locales = %+v", pc)
	}

	// 2. Accept-Language: en-US 返回英文错误与校验消息
	enAnon := newClient(t, srv)
	enAnon.locale = "en-US,en;q=0.9"
	badCred := enAnon.fail("POST", "/auth/login", map[string]string{"username": "admin", "password": "wrong"}, 401, 40103)
	if badCred.Message != "Invalid tenant, username, or password" {
		t.Fatalf("en bad credentials msg = %q", badCred.Message)
	}
	valEnv := enAnon.fail("POST", "/auth/login", map[string]string{"username": ""}, 400, 40000)
	if valEnv.Message != "Validation failed" || len(valEnv.Errors) == 0 {
		t.Fatalf("en validation envelope = %+v", valEnv)
	}

	// 3. 菜单与字典选项返回回填后的 i18nKey
	admin := newClient(t, srv)
	admin.locale = "en-US"
	admin.login("", "admin", "admin123")
	var menus []struct {
		I18nKey string `json:"i18nKey"`
		Title   string `json:"title"`
	}
	admin.ok("GET", "/auth/menus", nil, &menus)
	if len(menus) == 0 || menus[0].I18nKey == "" {
		t.Fatalf("menus missing i18nKey: %+v", menus)
	}
	var dictOpts []struct {
		Label   string `json:"label"`
		I18nKey string `json:"i18nKey"`
		Value   string `json:"value"`
	}
	admin.ok("GET", "/system/dicts/sys_common_status", nil, &dictOpts)
	if len(dictOpts) != 2 || dictOpts[0].I18nKey != "dict.sys_common_status.1" {
		t.Fatalf("dict options missing i18nKey: %+v", dictOpts)
	}

	// 4. 个人资料支持 locale / timezone 与国际电话格式，拒绝非法电话与不支持的语言
	admin.ok("PUT", "/auth/profile", map[string]any{
		"nickname": "Administrator",
		"phone":    "+1-415-555-0199",
		"locale":   "en-US",
		"timezone": "America/New_York",
	}, nil)
	var me struct {
		User struct {
			Phone    string `json:"phone"`
			Locale   string `json:"locale"`
			Timezone string `json:"timezone"`
		} `json:"user"`
	}
	admin.ok("GET", "/auth/me", nil, &me)
	if me.User.Phone != "+1-415-555-0199" || me.User.Locale != "en-US" || me.User.Timezone != "America/New_York" {
		t.Fatalf("profile after update = %+v", me.User)
	}
	// 非法电话与非法语言被 40000 拦截
	admin.fail("PUT", "/auth/profile", map[string]any{"nickname": "Admin", "phone": "not-a-phone"}, 400, 40000)
	admin.fail("PUT", "/auth/profile", map[string]any{"nickname": "Admin", "locale": "xx-YY"}, 400, 40000)
	// 恢复默认资料，避免影响后续测试
	admin.ok("PUT", "/auth/profile", map[string]any{"nickname": "管理员", "phone": "", "locale": "", "timezone": ""}, nil)
}

// TestSysConfig 验证全局参数配置、值类型校验、内置保护、租户覆盖与 /public/config 白名单参数防枚举。
func TestSysConfig(t *testing.T) {
	freshDB(t)
	srv := newServer(t, true)
	anon := newClient(t, srv)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 1. 内置参数已就绪且 /public/config 返回 publicVisible=true 的白名单参数
	var pub struct {
		AppName string            `json:"appName"`
		Params  map[string]string `json:"params"`
	}
	anon.ok("GET", "/public/config", nil, &pub)
	if pub.Params["sys.app.name"] != "RBAC Admin" || pub.Params["security.captcha.mode"] != "off" {
		t.Fatalf("public params = %+v", pub.Params)
	}
	if _, leaked := pub.Params["audit.log.retentionDays"]; leaked {
		t.Fatal("non-public config must not leak in /public/config")
	}

	// 2. 平台创建自定义可覆盖公开参数 + 类型校验 + 唯一冲突
	admin.fail("POST", "/system/configs", map[string]any{
		"key": "biz.maxRetry", "name": "重试次数", "value": "not-an-int", "valueType": "int",
	}, 400, 40000)
	var customID idResult
	admin.ok("POST", "/system/configs", map[string]any{
		"key": "biz.brandTitle", "name": "品牌标题", "value": "Global Brand", "valueType": "string",
		"groupName": "general", "overridable": true, "publicVisible": true,
	}, &customID)
	admin.fail("POST", "/system/configs", map[string]any{
		"key": "biz.brandTitle", "name": "重复", "value": "x", "valueType": "string",
	}, 409, 40900)
	// 内置参数禁止删除
	admin.fail("DELETE", "/system/configs/1", nil, 400, 40001)

	// 3. 新租户（使用标准套餐 1，包含 1700/1702）只能看到 overridable 项，并可覆盖与恢复默认
	var acme idResult
	admin.ok("POST", "/tenant/tenants", map[string]any{
		"code": "cfgcorp", "name": "Config Corp", "packageId": "1", "status": 1,
		"adminUsername": "cfgadmin", "adminPassword": "password123",
	}, &acme)
	tenantCli := newClient(t, srv)
	tenantCli.login("cfgcorp", "cfgadmin", "password123")

	// 租户无法新增/删除/修改全局定义
	tenantCli.fail("POST", "/system/configs", map[string]any{
		"key": "x.y", "name": "x", "value": "1", "valueType": "string",
	}, 403, 40300)
	tenantCli.fail("PUT", "/system/configs/"+customID.ID, map[string]any{
		"key": "biz.brandTitle", "name": "x", "value": "hack", "valueType": "string",
	}, 403, 40300)
	// 租户不能覆盖 overridable=false 的参数（id=9 audit.log.retentionDays）
	tenantCli.fail("PUT", "/system/configs/9/override", map[string]any{"value": "30"}, 400, 40001)

	// 租户覆盖 sys.app.name（id=1）与 biz.brandTitle -> /public/config?code=cfgcorp 与已登录态 /public/config 均返回租户覆盖值，未知租户返回全局值
	tenantCli.ok("PUT", "/system/configs/1/override", map[string]any{"value": "CfgCorp Admin"}, nil)
	tenantCli.ok("PUT", "/system/configs/"+customID.ID+"/override", map[string]any{"value": "CfgCorp Portal"}, nil)
	anon.ok("GET", "/public/config?code=cfgcorp", nil, &pub)
	if pub.AppName != "CfgCorp Admin" || pub.Params["sys.app.name"] != "CfgCorp Admin" {
		t.Fatalf("tenant override appName = %q, param = %q, want CfgCorp Admin", pub.AppName, pub.Params["sys.app.name"])
	}
	if pub.Params["biz.brandTitle"] != "CfgCorp Portal" {
		t.Fatalf("tenant override public param = %q, want CfgCorp Portal", pub.Params["biz.brandTitle"])
	}
	tenantCli.ok("GET", "/public/config", nil, &pub)
	if pub.AppName != "CfgCorp Admin" || pub.Params["sys.app.name"] != "CfgCorp Admin" {
		t.Fatalf("authenticated tenant /public/config appName = %q, param = %q, want CfgCorp Admin", pub.AppName, pub.Params["sys.app.name"])
	}
	admin.ok("GET", "/public/config", nil, &pub)
	if pub.AppName != "RBAC Admin" || pub.Params["sys.app.name"] != "RBAC Admin" {
		t.Fatalf("platform /public/config appName = %q, param = %q, want RBAC Admin", pub.AppName, pub.Params["sys.app.name"])
	}
	anon.ok("GET", "/public/config?code=nonexistent", nil, &pub)
	if pub.AppName != "RBAC Admin" || pub.Params["biz.brandTitle"] != "Global Brand" {
		t.Fatalf("unknown tenant fallback = %+v", pub)
	}

	// 租户恢复默认后 /public/config?code=cfgcorp 与已登录态均回到全局值
	tenantCli.ok("DELETE", "/system/configs/1/override", nil, nil)
	tenantCli.ok("DELETE", "/system/configs/"+customID.ID+"/override", nil, nil)
	anon.ok("GET", "/public/config?code=cfgcorp", nil, &pub)
	if pub.AppName != "RBAC Admin" || pub.Params["biz.brandTitle"] != "Global Brand" {
		t.Fatalf("after reset public config = %+v", pub)
	}
	tenantCli.ok("GET", "/public/config", nil, &pub)
	if pub.AppName != "RBAC Admin" {
		t.Fatalf("after reset authenticated appName = %q, want RBAC Admin", pub.AppName)
	}

	// 平台删除自定义参数
	admin.ok("DELETE", "/system/configs/"+customID.ID, nil, nil)
}

// TestCaptchaAndPasswordPolicy 验证验证码模式（always / afterFailures）、密码复杂度/历史复用、以及重置密码后 40303 强制改密。
func TestCaptchaAndPasswordPolicy(t *testing.T) {
	freshDB(t)
	srv, a := newServerWithApp(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
	})
	anon := newClient(t, srv)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 1. 开启验证码 always 模式（id=2 security.captcha.mode），验证缺失/错误验证码返回 40104，正确验证码登录成功
	admin.ok("PUT", "/system/configs/2", map[string]any{
		"key": "security.captcha.mode", "name": "登录验证码模式", "value": "always", "valueType": "string",
		"groupName": "security", "overridable": true, "publicVisible": true,
	}, nil)
	defer func() {
		// 恢复默认参数避免影响同库其他测试
		admin.ok("PUT", "/system/configs/2", map[string]any{
			"key": "security.captcha.mode", "name": "登录验证码模式", "value": "off", "valueType": "string",
			"groupName": "security", "overridable": true, "publicVisible": true,
		}, nil)
		admin.ok("PUT", "/system/configs/4", map[string]any{
			"key": "security.password.minLength", "name": "密码最小长度", "value": "6", "valueType": "int",
			"groupName": "security", "overridable": true, "publicVisible": false,
		}, nil)
		admin.ok("PUT", "/system/configs/5", map[string]any{
			"key": "security.password.requireComplexity", "name": "强制密码复杂度", "value": "false", "valueType": "bool",
			"groupName": "security", "overridable": true, "publicVisible": false,
		}, nil)
		admin.ok("PUT", "/system/configs/7", map[string]any{
			"key": "security.password.historyCount", "name": "历史密码不可复用次数", "value": "0", "valueType": "int",
			"groupName": "security", "overridable": true, "publicVisible": false,
		}, nil)
	}()

	anon.fail("POST", "/auth/login", map[string]any{"username": "admin", "password": "admin123"}, 401, 40104)
	var ch struct {
		CaptchaID string `json:"captchaId"`
		ImageData string `json:"imageData"`
		ExpiresIn int    `json:"expiresIn"`
	}
	anon.ok("GET", "/public/captcha", nil, &ch)
	if ch.CaptchaID == "" || ch.ImageData == "" || ch.ExpiresIn <= 0 {
		t.Fatalf("unexpected captcha challenge: %+v", ch)
	}
	ans, ok := captcha.PeekAnswerForTest(context.Background(), a.Cache, ch.CaptchaID)
	if !ok || len(ans) != 4 {
		t.Fatalf("captcha answer not cached: %q %v", ans, ok)
	}
	var tp tokenPair
	anon.ok("POST", "/auth/login", map[string]any{
		"username": "admin", "password": "admin123", "captchaId": ch.CaptchaID, "captchaCode": ans,
	}, &tp)
	if tp.AccessToken == "" {
		t.Fatal("expected access token with valid captcha")
	}
	// 同一验证码不可重放
	anon.fail("POST", "/auth/login", map[string]any{
		"username": "admin", "password": "admin123", "captchaId": ch.CaptchaID, "captchaCode": ans,
	}, 401, 40104)

	// 2. 切换 afterFailures=1，密码策略 minLength=8, requireComplexity=true, historyCount=2
	admin.ok("PUT", "/system/configs/2", map[string]any{
		"key": "security.captcha.mode", "name": "登录验证码模式", "value": "afterFailures", "valueType": "string",
		"groupName": "security", "overridable": true, "publicVisible": true,
	}, nil)
	admin.ok("PUT", "/system/configs/3", map[string]any{
		"key": "security.captcha.afterFailures", "name": "触发验证码的失败次数", "value": "1", "valueType": "int",
		"groupName": "security", "overridable": true, "publicVisible": false,
	}, nil)
	defer admin.ok("PUT", "/system/configs/3", map[string]any{
		"key": "security.captcha.afterFailures", "name": "触发验证码的失败次数", "value": "3", "valueType": "int",
		"groupName": "security", "overridable": true, "publicVisible": false,
	}, nil)
	admin.ok("PUT", "/system/configs/4", map[string]any{
		"key": "security.password.minLength", "name": "密码最小长度", "value": "8", "valueType": "int",
		"groupName": "security", "overridable": true, "publicVisible": false,
	}, nil)
	admin.ok("PUT", "/system/configs/5", map[string]any{
		"key": "security.password.requireComplexity", "name": "强制密码复杂度", "value": "true", "valueType": "bool",
		"groupName": "security", "overridable": true, "publicVisible": false,
	}, nil)
	admin.ok("PUT", "/system/configs/7", map[string]any{
		"key": "security.password.historyCount", "name": "历史密码不可复用次数", "value": "2", "valueType": "int",
		"groupName": "security", "overridable": true, "publicVisible": false,
	}, nil)

	// 弱密码创建用户被拒绝
	admin.fail("POST", "/system/users", map[string]any{
		"username": "pwduser", "password": "weakpassword", "nickname": "PwdUser", "status": 1, "roleIds": []string{},
	}, 400, 40000)
	var uid idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "pwduser", "password": "Strong123", "nickname": "PwdUser", "status": 1, "roleIds": []string{"1"},
	}, &uid)
	defer admin.ok("DELETE", "/system/users/"+uid.ID, nil, nil)

	// afterFailures=1：首次输错报 40103，第二次不带验证码报 40104
	anon.fail("POST", "/auth/login", map[string]any{"username": "pwduser", "password": "Wrong123"}, 401, 40103)
	anon.fail("POST", "/auth/login", map[string]any{"username": "pwduser", "password": "Strong123"}, 401, 40104)

	// 带正确验证码登录成功并清除失败计数
	anon.ok("GET", "/public/captcha", nil, &ch)
	ans, _ = captcha.PeekAnswerForTest(context.Background(), a.Cache, ch.CaptchaID)
	ucli := newClient(t, srv)
	ucli.ok("POST", "/auth/login", map[string]any{
		"username": "pwduser", "password": "Strong123", "captchaId": ch.CaptchaID, "captchaCode": ans,
	}, &tp)
	ucli.token = tp.AccessToken
	if tp.MustChangePwd {
		t.Fatal("newly created user should not have mustChangePwd=true")
	}

	// 3. 管理员重置密码 -> mustChangePwd=true -> 登录后调用业务接口返回 40303 -> 改密历史复用拦截 -> 改密后恢复正常
	admin.ok("PUT", "/system/users/"+uid.ID+"/password", map[string]any{"password": "Reset456"}, nil)
	tp = ucli.login("", "pwduser", "Reset456")
	if !tp.MustChangePwd {
		t.Fatal("expected mustChangePwd=true after admin password reset")
	}
	me := ucli.me()
	if !me.User.MustChangePwd {
		t.Fatal("expected /auth/me mustChangePwd=true")
	}
	ucli.fail("GET", "/system/users", nil, 403, 40303)
	// 不能复用当前密码或最近 2 次密码 Strong123
	ucli.fail("PUT", "/auth/password", map[string]any{"oldPassword": "Reset456", "newPassword": "Strong123"}, 400, 40000)
	// 改用全新合规密码成功
	ucli.ok("PUT", "/auth/password", map[string]any{"oldPassword": "Reset456", "newPassword": "BrandNew789"}, nil)
	me = ucli.me()
	if me.User.MustChangePwd {
		t.Fatal("expected mustChangePwd=false after changing password")
	}
	var p page
	ucli.ok("GET", "/system/users", nil, &p)
}

// TestFileStorage 验证文件上传/MIME安全校验/SVG强制附件下载/短时票据/删除与存储配置加密管理。
func TestFileStorage(t *testing.T) {
	freshDB(t)
	tmpDir := t.TempDir()
	// 默认 AllowPrivateOutbound=false 时，S3 内网/元数据端点必须被 SSRF 防护拦截
	srvStrict := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Storage.LocalDir = tmpDir
	})
	adminStrict := newClient(t, srvStrict)
	adminStrict.login("", "admin", "admin123")
	adminStrict.fail("POST", "/storages", map[string]any{
		"name": "SSRF S3", "driver": "s3", "isDefault": false,
		"endpoint": "http://169.254.169.254", "region": "us-east-1", "bucket": "rbac",
		"accessKeyId": "ak", "secretAccessKey": "sk", "forcePathStyle": true, "status": 1,
	}, 400, 40000)

	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Storage.LocalDir = tmpDir
		cfg.Security.AllowPrivateOutbound = true
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	upload := func(filename string, content []byte, bizType string) (*http.Response, envelope) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write(content)
		if bizType != "" {
			_ = mw.WriteField("bizType", bizType)
		}
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, admin.base+"/files", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+admin.token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("upload %s: %v", filename, err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var env envelope
		_ = json.Unmarshal(raw, &env)
		return res, env
	}

	// 1. 禁止的扩展名 & 伪装 MIME 均拒绝
	res, env := upload("evil.exe", []byte("MZ"), "")
	if res.StatusCode != 400 || env.Code != 40001 {
		t.Fatalf("expected 40001 for .exe, got %d/%d", res.StatusCode, env.Code)
	}
	res, env = upload("fake.png", []byte("<html><script>alert(1)</script></html>"), "")
	if res.StatusCode != 400 || env.Code != 40001 {
		t.Fatalf("expected 40001 for fake.png, got %d/%d", res.StatusCode, env.Code)
	}

	// 2. 上传 SVG 文件 -> 短时票据与直接下载均强制 attachment + nosniff + CSP sandbox
	svgBody := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10"/></svg>`)
	res, env = upload("brand.svg", svgBody, "general")
	if res.StatusCode != 200 || env.Code != 0 {
		t.Fatalf("upload svg failed: %d/%d %s", res.StatusCode, env.Code, env.Message)
	}
	var uploaded struct {
		ID        string `json:"id"`
		ObjectKey string `json:"objectKey"`
		Size      int64  `json:"size"`
	}
	_ = json.Unmarshal(env.Data, &uploaded)
	if uploaded.ID == "" || !strings.HasPrefix(uploaded.ObjectKey, "t/1/") || uploaded.Size != int64(len(svgBody)) {
		t.Fatalf("unexpected uploaded dto: %+v", uploaded)
	}

	// 列表可见
	var list page
	admin.ok("GET", "/files?keyword=brand", nil, &list)
	if list.Total != 1 {
		t.Fatalf("expected 1 file, got %d", list.Total)
	}

	// 短时票据下载
	var urlRes struct {
		URL       string `json:"url"`
		ExpiresIn int    `json:"expiresIn"`
	}
	admin.ok("GET", "/files/"+uploaded.ID+"/url", nil, &urlRes)
	if !strings.HasPrefix(urlRes.URL, "/api/v1/public/files/ticket/") {
		t.Fatalf("unexpected ticket url: %+v", urlRes)
	}
	dlRes, err := http.Get(srv.URL + urlRes.URL)
	if err != nil {
		t.Fatalf("ticket download: %v", err)
	}
	gotBody, _ := io.ReadAll(dlRes.Body)
	_ = dlRes.Body.Close()
	if dlRes.StatusCode != 200 || !bytes.Equal(gotBody, svgBody) {
		t.Fatalf("ticket body mismatch: status=%d len=%d", dlRes.StatusCode, len(gotBody))
	}
	if !strings.HasPrefix(dlRes.Header.Get("Content-Disposition"), "attachment;") ||
		dlRes.Header.Get("X-Content-Type-Options") != "nosniff" ||
		dlRes.Header.Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("missing security headers on svg download: %+v", dlRes.Header)
	}

	// 3. 存储配置 CRUD：新增 S3 配置，密钥加密存库不回显，默认存储不可删除
	var s3ID idResult
	admin.ok("POST", "/storages", map[string]any{
		"name": "MinIO Dev", "driver": "s3", "isDefault": false,
		"endpoint": "http://127.0.0.1:9000", "region": "us-east-1", "bucket": "rbac",
		"accessKeyId": "minioadmin", "secretAccessKey": "super-secret-value",
		"forcePathStyle": true, "status": 1, "remark": "dev",
	}, &s3ID)
	var storages []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		HasSecret bool   `json:"hasSecret"`
	}
	admin.ok("GET", "/storages", nil, &storages)
	if len(storages) < 2 {
		t.Fatalf("expected >=2 storages, got %+v", storages)
	}
	// 默认本地存储不可删除
	admin.fail("DELETE", "/storages/1", nil, 400, 40001)
	// 更新 S3 不传密钥应保留原密钥
	admin.ok("PUT", "/storages/"+s3ID.ID, map[string]any{
		"name": "MinIO Dev", "driver": "s3", "isDefault": false,
		"endpoint": "http://127.0.0.1:9000", "region": "us-east-1", "bucket": "rbac",
		"accessKeyId": "minioadmin", "secretAccessKey": "",
		"forcePathStyle": true, "status": 1, "remark": "updated",
	}, nil)
	admin.ok("DELETE", "/storages/"+s3ID.ID, nil, nil)

	// 4. 删除文件后列表为空
	admin.ok("DELETE", "/files/"+uploaded.ID, nil, nil)
	admin.ok("GET", "/files?keyword=brand", nil, &list)
	if list.Total != 0 {
		t.Fatalf("expected 0 files after delete, got %d", list.Total)
	}
}

// TestProfileEnhancements 验证头像上传（仅图片+短时预览链接）、我的会话自助下线与我的登录记录。
func TestProfileEnhancements(t *testing.T) {
	freshDB(t)
	tmpDir := t.TempDir()
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Storage.LocalDir = tmpDir
	})
	s1 := newClient(t, srv)
	s1.login("", "admin", "admin123")
	s2 := newClient(t, srv)
	s2.login("", "admin", "admin123")

	// 1. 头像上传：拒绝非图片，接受合法 PNG 并可在 /auth/me 拿到短时链接
	uploadAvatar := func(name string, data []byte) (*http.Response, envelope) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = fw.Write(data)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, s1.base+"/auth/me/avatar", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+s1.token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("upload avatar: %v", err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var env envelope
		_ = json.Unmarshal(raw, &env)
		return res, env
	}
	res, env := uploadAvatar("notes.txt", []byte("plain text"))
	if res.StatusCode != 400 || env.Code != 40001 {
		t.Fatalf("expected 40001 for txt avatar, got %d/%d", res.StatusCode, env.Code)
	}
	// Minimal 1x1 PNG header bytes (enough for http.DetectContentType -> image/png)
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xDE,
	}
	res, env = uploadAvatar("me.png", pngBytes)
	if res.StatusCode != 200 || env.Code != 0 {
		t.Fatalf("upload png avatar failed: %d/%d %s", res.StatusCode, env.Code, env.Message)
	}
	var me struct {
		User struct {
			Avatar string `json:"avatar"`
		} `json:"user"`
	}
	s1.ok("GET", "/auth/me", nil, &me)
	if !strings.HasPrefix(me.User.Avatar, "/api/v1/public/files/ticket/") {
		t.Fatalf("expected live avatar ticket url, got %q", me.User.Avatar)
	}
	imgRes, err := http.Get(srv.URL + me.User.Avatar)
	if err != nil || imgRes.StatusCode != 200 {
		t.Fatalf("fetch avatar failed: %v %v", err, imgRes)
	}
	_ = imgRes.Body.Close()

	// 2. 我的会话：至少 2 条，包含 expiresAt，禁止下线当前会话，下线另一会话后对方收到 40102
	var sessions []struct {
		ID        string `json:"id"`
		ExpiresAt string `json:"expiresAt"`
		Current   bool   `json:"current"`
	}
	s1.ok("GET", "/auth/me/sessions", nil, &sessions)
	if len(sessions) < 2 {
		t.Fatalf("expected >=2 sessions, got %d", len(sessions))
	}
	for _, s := range sessions {
		if s.ExpiresAt == "" {
			t.Fatalf("expected non-empty expiresAt in /auth/me/sessions, got %+v", s)
		}
	}
	var currentID, otherID string
	for _, s := range sessions {
		if s.Current {
			currentID = s.ID
		} else if otherID == "" {
			otherID = s.ID
		}
	}
	s1.fail("DELETE", "/auth/me/sessions/"+currentID, nil, 400, 40001)
	s1.ok("DELETE", "/auth/me/sessions/"+otherID, nil, nil)
	s2.fail("GET", "/auth/me", nil, 401, 40102)

	// 3. 我的登录记录
	var logs page
	s1.ok("GET", "/auth/me/login-logs?page=1&pageSize=10", nil, &logs)
	if logs.Total < 2 {
		t.Fatalf("expected >=2 login logs, got %d", logs.Total)
	}
}

// TestPostManagement 验证岗位 CRUD、编码冲突、用户多岗位绑定/筛选与引用保护。
func TestPostManagement(t *testing.T) {
	freshDB(t)
	srv := newServer(t, false)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	var p1, p2 idResult
	admin.ok("POST", "/system/posts", map[string]any{"code": "cto", "name": "CTO", "sort": 1, "status": 1, "remark": "tech lead"}, &p1)
	admin.ok("POST", "/system/posts", map[string]any{"code": "swe", "name": "Software Engineer", "sort": 2, "status": 1}, &p2)
	admin.fail("POST", "/system/posts", map[string]any{"code": "cto", "name": "Dup", "status": 1}, 409, 40900)

	var opts []struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}
	admin.ok("GET", "/system/posts/options", nil, &opts)
	if len(opts) < 2 {
		t.Fatalf("expected >=2 post options, got %+v", opts)
	}

	// 创建带多岗位的用户
	var uid idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "postuser", "password": "password123", "nickname": "Post User",
		"deptId": "101", "status": 1, "roleIds": []string{}, "postIds": []string{p1.ID, p2.ID},
	}, &uid)
	var u struct {
		Posts []struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		} `json:"posts"`
	}
	admin.ok("GET", "/system/users/"+uid.ID, nil, &u)
	if len(u.Posts) != 2 {
		t.Fatalf("expected 2 posts on user, got %+v", u.Posts)
	}

	// 按 postId 筛选用户
	var filtered page
	admin.ok("GET", "/system/users?postId="+p1.ID, nil, &filtered)
	if filtered.Total != 1 {
		t.Fatalf("expected 1 user for post cto, got %d", filtered.Total)
	}

	// 被用户引用的岗位不可删除
	admin.fail("DELETE", "/system/posts/"+p1.ID, nil, 400, 40001)

	// 删除用户后可正常删除岗位
	admin.ok("DELETE", "/system/users/"+uid.ID, nil, nil)
	admin.ok("DELETE", "/system/posts/"+p1.ID, nil, nil)
	admin.ok("DELETE", "/system/posts/"+p2.ID, nil, nil)
}

// TestNoticeModule 验证可选模块 notice 关闭时返回 40400 且隐藏菜单，开启后支持草稿/发布/附件/未读计数与已读回执。
func TestNoticeModule(t *testing.T) {
	freshDB(t)
	// 1. 默认关闭时 fail-closed 返回 40400 且菜单不可见
	srvOff := newServer(t, false)
	adminOff := newClient(t, srvOff)
	adminOff.login("", "admin", "admin123")
	adminOff.fail("GET", "/message/notices", nil, 404, 40400)
	adminOff.fail("GET", "/message/notices/published", nil, 404, 40400)
	var menusOff []node
	adminOff.ok("GET", "/auth/menus", nil, &menusOff)
	if slices.Contains(titles(menusOff), "通知公告") {
		t.Fatal("notice menu must be hidden when feature=notice is disabled")
	}

	// 2. 开启 notice 后菜单可见，支持草稿/发布/附件下载权限/已读
	tmpDir := t.TempDir()
	srvOn := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["notice"] = true
		cfg.Storage.LocalDir = tmpDir
	})
	admin := newClient(t, srvOn)
	admin.login("", "admin", "admin123")
	var menusOn []node
	admin.ok("GET", "/auth/menus", nil, &menusOn)
	if !slices.Contains(titles(menusOn), "通知公告") {
		t.Fatalf("notice menu should appear when feature=notice enabled, got %v", titles(menusOn))
	}

	// 创建一个无 files:file:download 权限的普通成员，验证草稿附件不可读、发布后可下载
	admin.ok("POST", "/system/users", map[string]any{
		"username": "notice_reader", "password": "Password1", "nickname": "Reader",
		"deptId": "102", "status": 1, "roleIds": []string{},
	}, nil)
	reader := newClient(t, srvOn)
	reader.login("", "notice_reader", "Password1")

	// 上传公告附件
	attPayload := []byte("Maintenance schedule PDF/TXT details")
	var attBuf bytes.Buffer
	attMW := multipart.NewWriter(&attBuf)
	attFW, _ := attMW.CreateFormFile("file", "schedule.txt")
	_, _ = attFW.Write(attPayload)
	_ = attMW.WriteField("bizType", "notice")
	_ = attMW.Close()
	attReq, _ := http.NewRequest(http.MethodPost, admin.base+"/files", &attBuf)
	attReq.Header.Set("Content-Type", attMW.FormDataContentType())
	attReq.Header.Set("Authorization", "Bearer "+admin.token)
	attRes, err := http.DefaultClient.Do(attReq)
	if err != nil {
		t.Fatalf("upload notice attachment: %v", err)
	}
	attRaw, _ := io.ReadAll(attRes.Body)
	_ = attRes.Body.Close()
	var attEnv envelope
	_ = json.Unmarshal(attRaw, &attEnv)
	var attFile idResult
	_ = json.Unmarshal(attEnv.Data, &attFile)
	if attRes.StatusCode != 200 || attFile.ID == "" {
		t.Fatalf("upload notice attachment failed: %d %s", attRes.StatusCode, string(attRaw))
	}

	// 创建草稿（status=2）不在已发布列表中，且草稿附件对非上传者不可下载（40400）
	var nid idResult
	admin.ok("POST", "/message/notices", map[string]any{
		"title": "System Maintenance", "noticeType": "announcement",
		"content": "# Maintenance\nTonight at 02:00 UTC.", "status": 2, "attachmentIds": []string{attFile.ID},
	}, &nid)
	reader.fail("GET", "/files/"+attFile.ID+"/url", nil, 404, 40400)

	var pub struct {
		Total       int `json:"total"`
		UnreadCount int `json:"unreadCount"`
		Items       []struct {
			ID          string `json:"id"`
			Read        bool   `json:"read"`
			Attachments []struct {
				ID string `json:"id"`
			} `json:"attachments"`
		} `json:"items"`
	}
	admin.ok("GET", "/message/notices/published", nil, &pub)
	if pub.Total != 0 || pub.UnreadCount != 0 {
		t.Fatalf("draft should not appear in published: %+v", pub)
	}

	// 发布后 unreadCount=1 -> 普通成员可获取已发布公告附件的短时链接并下载 -> 标记已读后 unreadCount=0
	admin.ok("PUT", "/message/notices/"+nid.ID, map[string]any{
		"title": "System Maintenance", "noticeType": "announcement",
		"content": "# Maintenance\nTonight at 02:00 UTC.", "status": 1, "attachmentIds": []string{attFile.ID},
	}, nil)
	reader.ok("GET", "/message/notices/published", nil, &pub)
	if pub.Total != 1 || len(pub.Items[0].Attachments) != 1 || pub.Items[0].Attachments[0].ID != attFile.ID {
		t.Fatalf("expected published notice with attachment for reader, got %+v", pub)
	}
	var dlURL struct {
		URL string `json:"url"`
	}
	reader.ok("GET", "/files/"+attFile.ID+"/url", nil, &dlURL)
	dlRes, err := http.Get(srvOn.URL + dlURL.URL)
	if err != nil {
		t.Fatalf("download notice attachment: %v", err)
	}
	gotAtt, _ := io.ReadAll(dlRes.Body)
	_ = dlRes.Body.Close()
	if dlRes.StatusCode != 200 || !bytes.Equal(gotAtt, attPayload) {
		t.Fatalf("notice attachment download mismatch: status=%d body=%q", dlRes.StatusCode, string(gotAtt))
	}

	admin.ok("GET", "/message/notices/published", nil, &pub)
	if pub.Total != 1 || pub.UnreadCount != 1 || pub.Items[0].Read {
		t.Fatalf("expected 1 unread published notice, got %+v", pub)
	}
	admin.ok("POST", "/message/notices/"+nid.ID+"/read", nil, nil)
	admin.ok("POST", "/message/notices/"+nid.ID+"/read", nil, nil) // idempotent
	admin.ok("GET", "/message/notices/published", nil, &pub)
	if pub.UnreadCount != 0 || !pub.Items[0].Read {
		t.Fatalf("expected read notice, got %+v", pub)
	}
	admin.ok("DELETE", "/message/notices/"+nid.ID, nil, nil)
}

// TestLogEnhancements 验证登录/操作日志 CSV 导出（双语表头）、批量删除与清空。
func TestLogEnhancements(t *testing.T) {
	freshDB(t)
	srv := newServer(t, false)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 导出登录日志 CSV（en-US）
	req, _ := http.NewRequest(http.MethodGet, admin.base+"/monitor/login-logs/export", nil)
	req.Header.Set("Authorization", "Bearer "+admin.token)
	req.Header.Set("Accept-Language", "en-US")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("export login logs: %v", err)
	}
	csvBytes, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(csvBytes), "Username,Result,Message") {
		t.Fatalf("unexpected login csv: status=%d body=%q", res.StatusCode, string(csvBytes))
	}

	// 取第一条登录日志批量删除
	var list struct {
		Total int `json:"total"`
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	admin.ok("GET", "/monitor/login-logs?page=1&pageSize=10", nil, &list)
	if len(list.Items) == 0 {
		t.Fatal("expected at least 1 login log")
	}
	admin.ok("POST", "/monitor/login-logs/batch-delete", map[string]any{"ids": []string{list.Items[0].ID}}, nil)
	admin.ok("DELETE", "/monitor/login-logs/clear", nil, nil)
	admin.ok("GET", "/monitor/login-logs?page=1&pageSize=10", nil, &list)
	if list.Total != 0 {
		t.Fatalf("expected 0 login logs after clear, got %d", list.Total)
	}

	// 操作日志导出与清空
	req2, _ := http.NewRequest(http.MethodGet, admin.base+"/monitor/operation-logs/export", nil)
	req2.Header.Set("Authorization", "Bearer "+admin.token)
	req2.Header.Set("Accept-Language", "zh-CN")
	res2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("export op logs: %v", err)
	}
	opCSV, _ := io.ReadAll(res2.Body)
	_ = res2.Body.Close()
	if res2.StatusCode != 200 || !strings.Contains(string(opCSV), "操作人,方法,路径") {
		t.Fatalf("unexpected oper csv: status=%d body=%q", res2.StatusCode, string(opCSV))
	}
	admin.ok("DELETE", "/monitor/operation-logs/clear", nil, nil)
}

// TestScheduledJobs 验证可选模块 job 开关关闭返回 40400，开启后支持处理器白名单校验、Cron 校验、立即执行与执行日志。
func TestScheduledJobs(t *testing.T) {
	freshDB(t)
	srvOff := newServer(t, false)
	cOff := newClient(t, srvOff)
	cOff.login("", "admin", "admin123")
	cOff.fail("GET", "/monitor/jobs", nil, 404, 40400)

	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["job"] = true
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	var handlers []struct {
		Name string `json:"name"`
	}
	admin.ok("GET", "/monitor/jobs/handlers", nil, &handlers)
	if len(handlers) < 3 {
		t.Fatalf("expected >=3 built-in job handlers, got %+v", handlers)
	}

	// 未注册处理器与非法 Cron 均被拒绝
	admin.fail("POST", "/monitor/jobs", map[string]any{
		"name": "Evil", "handler": "os.exec", "cronExpr": "* * * * *", "status": 1,
	}, 400, 40000)
	admin.fail("POST", "/monitor/jobs", map[string]any{
		"name": "BadCron", "handler": "log.cleanup", "cronExpr": "not-a-cron", "status": 1,
	}, 400, 40000)

	// 创建并立即执行一次
	var jid idResult
	admin.ok("POST", "/monitor/jobs", map[string]any{
		"name": "Manual Cleanup", "handler": "session.cleanup", "cronExpr": "0 4 * * *", "status": 2,
	}, &jid)
	var runLog struct {
		Status  int16  `json:"status"`
		Message string `json:"message"`
	}
	admin.ok("POST", "/monitor/jobs/"+jid.ID+"/run", nil, &runLog)
	if runLog.Status != 1 || !strings.Contains(runLog.Message, "sessionsDeleted=") {
		t.Fatalf("unexpected run log: %+v", runLog)
	}
	var logs page
	admin.ok("GET", "/monitor/jobs/logs?jobId="+jid.ID, nil, &logs)
	if logs.Total != 1 {
		t.Fatalf("expected 1 job log, got %d", logs.Total)
	}
	admin.ok("PUT", "/monitor/jobs/"+jid.ID+"/status", map[string]any{"status": 1}, nil)
	admin.ok("DELETE", "/monitor/jobs/"+jid.ID, nil, nil)
}

// TestServerAndCacheMonitor 验证可选模块 server-monitor 关闭返回 40400，开启后返回服务/DB/缓存状态与键管理。
func TestServerAndCacheMonitor(t *testing.T) {
	freshDB(t)
	srvOff := newServer(t, false)
	cOff := newClient(t, srvOff)
	cOff.login("", "admin", "admin123")
	cOff.fail("GET", "/monitor/server", nil, 404, 40400)
	cOff.fail("GET", "/monitor/cache", nil, 404, 40400)

	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["server-monitor"] = true
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	var ss struct {
		NumCPU   int    `json:"numCpu"`
		DBDriver string `json:"dbDriver"`
	}
	admin.ok("GET", "/monitor/server", nil, &ss)
	if ss.NumCPU <= 0 || ss.DBDriver == "" {
		t.Fatalf("unexpected server stats: %+v", ss)
	}
	var cs struct {
		Driver   string `json:"driver"`
		KeyCount int64  `json:"keyCount"`
	}
	admin.ok("GET", "/monitor/cache", nil, &cs)
	if cs.Driver != "memory" || cs.KeyCount <= 0 {
		t.Fatalf("unexpected cache stats: %+v", cs)
	}
	var keys []struct {
		Key string `json:"key"`
	}
	admin.ok("GET", "/monitor/cache/keys?prefix=perm:", nil, &keys)
	if len(keys) == 0 {
		t.Fatal("expected at least 1 perm:* cache key")
	}
	admin.ok("DELETE", "/monitor/cache/keys?key="+keys[0].Key, nil, nil)
	// 安全敏感缓存键（如会话吊销键）禁止手动删除
	admin.fail("DELETE", "/monitor/cache/keys?key=sess:revoked:1", nil, 400, 40001)
}

// TestImportExportAndBatch 验证用户模板下载、逐行校验导入报告、用户/角色 CSV 导出（含 postId 筛选与公式注入防护）以及批量启停与删除。
func TestImportExportAndBatch(t *testing.T) {
	freshDB(t)
	srv := newServer(t, false)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 1. 模板下载（en-US）
	req, _ := http.NewRequest(http.MethodGet, admin.base+"/system/users/import-template", nil)
	req.Header.Set("Authorization", "Bearer "+admin.token)
	req.Header.Set("Accept-Language", "en-US")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("template: %v", err)
	}
	tpl, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(tpl), "username,nickname,password") {
		t.Fatalf("unexpected template: %d %q", res.StatusCode, string(tpl))
	}

	// 2. 批量导入 CSV：1 行成功，1 行弱密码失败，1 行重复 admin 失败
	csvContent := "username,nickname,password,phone,email,status,remark\n" +
		"imp_ok,Imp OK,Pass1234,+1-415-555-0111,imp1@example.com,1,ok\n" +
		"imp_bad,Imp Bad,123,,bad@example.com,1,short pwd\n" +
		"admin,Dup Admin,Pass1234,,dup@example.com,1,dup\n"
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "users.csv")
	_, _ = fw.Write([]byte(csvContent))
	_ = mw.Close()
	impReq, _ := http.NewRequest(http.MethodPost, admin.base+"/system/users/import", &buf)
	impReq.Header.Set("Content-Type", mw.FormDataContentType())
	impReq.Header.Set("Authorization", "Bearer "+admin.token)
	impRes, err := http.DefaultClient.Do(impReq)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	impRaw, _ := io.ReadAll(impRes.Body)
	_ = impRes.Body.Close()
	var env envelope
	_ = json.Unmarshal(impRaw, &env)
	var report struct {
		Total     int `json:"total"`
		Succeeded int `json:"succeeded"`
		Failed    int `json:"failed"`
		Errors    []struct {
			Row int `json:"row"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(env.Data, &report)
	if report.Total != 3 || report.Succeeded != 1 || report.Failed != 2 || len(report.Errors) != 2 {
		t.Fatalf("unexpected import report: %+v", report)
	}

	// 3. 导出用户 & 角色 CSV（验证 postId 筛选与 CSV 公式注入转义）
	var postID idResult
	admin.ok("POST", "/system/posts", map[string]any{"code": "csv_post", "name": "CSV Post", "status": 1}, &postID)
	var csvUser idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "csv_formula", "password": "Password1", "nickname": "-2+3+cmd|' /C calc'!A0",
		"status": 1, "roleIds": []string{}, "postIds": []string{postID.ID},
	}, &csvUser)
	expPostReq, _ := http.NewRequest(http.MethodGet, admin.base+"/system/users/export?postId="+postID.ID, nil)
	expPostReq.Header.Set("Authorization", "Bearer "+admin.token)
	expPostRes, err := http.DefaultClient.Do(expPostReq)
	if err != nil {
		t.Fatalf("export by postId: %v", err)
	}
	expPostBody, _ := io.ReadAll(expPostRes.Body)
	_ = expPostRes.Body.Close()
	if expPostRes.StatusCode != 200 || !strings.Contains(string(expPostBody), "csv_formula") || strings.Contains(string(expPostBody), "imp_ok") {
		t.Fatalf("expected only postId-filtered user in export, got %d %q", expPostRes.StatusCode, string(expPostBody))
	}
	if !strings.Contains(string(expPostBody), "'-2+3+cmd") {
		t.Fatalf("expected formula-injection cell prefixed with single quote, got %q", string(expPostBody))
	}
	admin.ok("DELETE", "/system/users/"+csvUser.ID, nil, nil)
	admin.ok("DELETE", "/system/posts/"+postID.ID, nil, nil)

	expReq, _ := http.NewRequest(http.MethodGet, admin.base+"/system/users/export?keyword=imp_ok", nil)
	expReq.Header.Set("Authorization", "Bearer "+admin.token)
	expRes, _ := http.DefaultClient.Do(expReq)
	expBody, _ := io.ReadAll(expRes.Body)
	_ = expRes.Body.Close()
	if expRes.StatusCode != 200 || !strings.Contains(string(expBody), "imp_ok") {
		t.Fatalf("unexpected user export: %d %q", expRes.StatusCode, string(expBody))
	}
	reReq, _ := http.NewRequest(http.MethodGet, admin.base+"/system/roles/export", nil)
	reReq.Header.Set("Authorization", "Bearer "+admin.token)
	reRes, _ := http.DefaultClient.Do(reReq)
	reBody, _ := io.ReadAll(reRes.Body)
	_ = reRes.Body.Close()
	if reRes.StatusCode != 200 || !strings.Contains(string(reBody), "super_admin") {
		t.Fatalf("unexpected role export: %d %q", reRes.StatusCode, string(reBody))
	}

	// 4. 批量停用 & 批量删除刚导入的用户
	var uList struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	admin.ok("GET", "/system/users?keyword=imp_ok", nil, &uList)
	if len(uList.Items) != 1 {
		t.Fatalf("expected 1 imported user, got %d", len(uList.Items))
	}
	uid := uList.Items[0].ID
	admin.ok("PUT", "/system/users/batch-status", map[string]any{"ids": []string{uid}, "status": 2}, nil)
	admin.ok("POST", "/system/users/batch-delete", map[string]any{"ids": []string{uid}}, nil)
}

// TestRoleUsersAndUnlock 验证角色视角批量授权/取消用户以及管理员解锁登录失败锁定。
func TestRoleUsersAndUnlock(t *testing.T) {
	freshDB(t)
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Security.LoginMaxFailures = 2
	})
	anon := newClient(t, srv)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	var rid, uid idResult
	admin.ok("POST", "/system/roles", map[string]any{"code": "ops", "name": "Ops", "status": 1}, &rid)
	admin.ok("POST", "/system/users", map[string]any{
		"username": "lockme", "password": "password123", "nickname": "Lock Me", "status": 1, "roleIds": []string{},
	}, &uid)
	defer func() {
		admin.ok("DELETE", "/system/users/"+uid.ID, nil, nil)
		admin.ok("DELETE", "/system/roles/"+rid.ID, nil, nil)
	}()

	// 1. 角色分配用户与取消分配
	admin.ok("POST", "/system/roles/"+rid.ID+"/users", map[string]any{"ids": []string{uid.ID}}, nil)
	var assigned page
	admin.ok("GET", "/system/roles/"+rid.ID+"/users?assigned=true", nil, &assigned)
	if assigned.Total != 1 {
		t.Fatalf("expected 1 assigned user, got %d", assigned.Total)
	}
	admin.ok("POST", "/system/roles/"+rid.ID+"/users/unassign", map[string]any{"ids": []string{uid.ID}}, nil)
	admin.ok("GET", "/system/roles/"+rid.ID+"/users?assigned=true", nil, &assigned)
	if assigned.Total != 0 {
		t.Fatalf("expected 0 assigned users after unassign, got %d", assigned.Total)
	}

	// 2. 连续 2 次登录失败锁定 (42900) -> 管理员解锁 -> 立刻可登录
	anon.fail("POST", "/auth/login", map[string]any{"username": "lockme", "password": "bad"}, 401, 40103)
	anon.fail("POST", "/auth/login", map[string]any{"username": "lockme", "password": "bad"}, 401, 40103)
	anon.fail("POST", "/auth/login", map[string]any{"username": "lockme", "password": "password123"}, 429, 42900)
	admin.ok("POST", "/system/users/"+uid.ID+"/unlock", nil, nil)
	ucli := newClient(t, srv)
	ucli.login("", "lockme", "password123")
}

// TestSecurityHardening 验证并发会话上限踢出旧会话、全局每分钟限流与 IP 黑名单。
func TestSecurityHardening(t *testing.T) {
	freshDB(t)
	srv := newServer(t, false)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	defer func() {
		// 直接恢复数据库默认 0/空，避免 IP 黑名单阻断清理请求
		_ = db.Raw().Model(&model.SysConfig{}).Where("id = ?", 10).Update("config_value", "").Error
		_ = db.Raw().Model(&model.SysConfig{}).Where("id = ?", 11).Update("config_value", "0").Error
		_ = db.Raw().Model(&model.SysConfig{}).Where("id = ?", 12).Update("config_value", "0").Error
	}()

	// 1. 并发会话上限=1：第二个会话登录后，第一个会话立即失效 (40102)
	admin.ok("PUT", "/system/configs/12", map[string]any{
		"key": "security.session.maxConcurrent", "name": "单用户最大并发会话", "value": "1", "valueType": "int",
		"groupName": "security", "overridable": true, "publicVisible": false,
	}, nil)
	var uid idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "concuser", "password": "password123", "nickname": "Conc", "status": 1, "roleIds": []string{},
	}, &uid)
	defer admin.ok("DELETE", "/system/users/"+uid.ID, nil, nil)
	c1 := newClient(t, srv)
	c1.login("", "concuser", "password123")
	c2 := newClient(t, srv)
	c2.login("", "concuser", "password123")
	c1.fail("GET", "/auth/me", nil, 401, 40102)
	c2.me()

	// 2. 全局限流 rpm=2：连续请求超出后返回 42900
	srvRL := newServer(t, false)
	adminRL := newClient(t, srvRL)
	adminRL.login("", "admin", "admin123")
	adminRL.ok("PUT", "/system/configs/11", map[string]any{
		"key": "security.ratelimit.rpm", "name": "单 IP 每分钟限流", "value": "2", "valueType": "int",
		"groupName": "security", "overridable": false, "publicVisible": false,
	}, nil)
	anonRL := newClient(t, srvRL)
	anonRL.ok("GET", "/health", nil, nil)
	anonRL.ok("GET", "/health", nil, nil)
	anonRL.fail("GET", "/health", nil, 429, 42900)
	// 用独立客户端恢复 rpm=0
	srvClean := newServer(t, false)
	ac := newClient(t, srvClean)
	ac.login("", "admin", "admin123")
	ac.ok("PUT", "/system/configs/11", map[string]any{
		"key": "security.ratelimit.rpm", "name": "单 IP 每分钟限流", "value": "0", "valueType": "int",
		"groupName": "security", "overridable": false, "publicVisible": false,
	}, nil)

	// 3. IP 黑名单命中 127.0.0.1/32 -> 40300（同时用 DB 直接恢复避免自身被挡）
	ac.ok("PUT", "/system/configs/10", map[string]any{
		"key": "security.ip.blacklist", "name": "IP 黑名单", "value": "127.0.0.1/32,::1", "valueType": "string",
		"groupName": "security", "overridable": false, "publicVisible": false,
	}, nil)
	srvBL := newServer(t, false)
	newClient(t, srvBL).fail("GET", "/health", nil, 403, 40300)
}

// TestDevtoolsApiDocs 验证接口文档接口在 prod 环境恒返回 40400，仅在 dev 且开启 devtools 时可用。
func TestDevtoolsApiDocs(t *testing.T) {
	freshDB(t)
	srvProd := newServerWith(t, func(cfg *config.Config) {
		cfg.App.Env = "prod"
		cfg.Features["devtools"] = true
	})
	prodCli := newClient(t, srvProd)
	prodCli.login("", "admin", "admin123")
	prodCli.fail("GET", "/devtools/openapi", nil, 404, 40400)

	srvDev := newServerWith(t, func(cfg *config.Config) {
		cfg.App.Env = "dev"
		cfg.Features["devtools"] = true
	})
	devCli := newClient(t, srvDev)
	devCli.login("", "admin", "admin123")
	var doc struct {
		Title     string `json:"title"`
		Endpoints []struct {
			OperationID string `json:"operationId"`
		} `json:"endpoints"`
	}
	devCli.ok("GET", "/devtools/openapi", nil, &doc)
	if doc.Title == "" || len(doc.Endpoints) < 50 {
		t.Fatalf("unexpected openapi doc: title=%q endpoints=%d", doc.Title, len(doc.Endpoints))
	}
}
