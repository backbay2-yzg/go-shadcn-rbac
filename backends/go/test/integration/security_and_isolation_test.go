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

	"rbac/server/internal/app"
	"rbac/server/internal/config"
	"rbac/server/internal/module/job"
	"time"
)

// TestVerifyPasswordEndpoint 验证 POST /auth/verify-password：
// 正确密码返回 200 且不新增会话，错误密码返回 40103（非 40101），连续错误触发 42900，且在 mustChangePwd=true 时仍允许解锁。
func TestVerifyPasswordEndpoint(t *testing.T) {
	freshDB(t)
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Security.LoginMaxFailures = 2
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	var uid idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "lockuser", "password": "Password1", "nickname": "Lock User", "status": 1, "roleIds": []string{},
	}, &uid)
	// 重置密码使 mustChangePwd=true，验证锁屏解锁接口在 PasswordGuard 豁免名单内
	admin.ok("PUT", "/system/users/"+uid.ID+"/password", map[string]any{"password": "ResetPwd1"}, nil)

	uc := newClient(t, srv)
	uc.login("", "lockuser", "ResetPwd1")

	var beforeSess []map[string]any
	admin.ok("GET", "/monitor/online-sessions?username=lockuser", nil, &struct {
		Items *[]map[string]any `json:"items"`
	}{Items: &beforeSess})

	// 正确密码返回 200，且不会签发新会话
	uc.ok("POST", "/auth/verify-password", map[string]any{"password": "ResetPwd1"}, nil)
	var afterSess []map[string]any
	admin.ok("GET", "/monitor/online-sessions?username=lockuser", nil, &struct {
		Items *[]map[string]any `json:"items"`
	}{Items: &afterSess})
	if len(afterSess) != len(beforeSess) {
		t.Fatalf("verify-password must not mint a new session: before=%d after=%d", len(beforeSess), len(afterSess))
	}

	// 错误密码返回 40103（不能是 40101），连续失败达到上限返回 42900
	uc.fail("POST", "/auth/verify-password", map[string]any{"password": "wrong1"}, 401, 40103)
	uc.fail("POST", "/auth/verify-password", map[string]any{"password": "wrong2"}, 401, 40103)
	uc.fail("POST", "/auth/verify-password", map[string]any{"password": "ResetPwd1"}, 429, 42900)
}

// TestEmptyDirPruning 验证当消息中心下所有可选模块（notice/message/notify）均关闭时，
// /auth/menus 与 /system/permissions/options 均递归裁剪空目录「消息中心」(5000)。
func TestEmptyDirPruning(t *testing.T) {
	freshDB(t)

	srvOff := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
	})
	adminOff := newClient(t, srvOff)
	adminOff.login("", "admin", "admin123")

	var menusOff, optsOff []node
	adminOff.ok("GET", "/auth/menus", nil, &menusOff)
	adminOff.ok("GET", "/system/permissions/options", nil, &optsOff)
	if slices.Contains(titles(menusOff), "消息中心") {
		t.Fatalf("empty dir 消息中心 must be pruned from /auth/menus: %v", titles(menusOff))
	}
	if slices.Contains(titles(optsOff), "消息中心") {
		t.Fatalf("empty dir 消息中心 must be pruned from /system/permissions/options: %v", titles(optsOff))
	}

	// 开启 notice 后，消息中心下存在可见子菜单「通知公告」，此时应保留
	srvOn := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["notice"] = true
	})
	adminOn := newClient(t, srvOn)
	adminOn.login("", "admin", "admin123")
	var menusOn, optsOn []node
	adminOn.ok("GET", "/auth/menus", nil, &menusOn)
	adminOn.ok("GET", "/system/permissions/options", nil, &optsOn)
	if !slices.Contains(titles(menusOn), "消息中心") || !slices.Contains(titles(optsOn), "消息中心") {
		t.Fatalf("expected 消息中心 present when notice enabled: menus=%v opts=%v", titles(menusOn), titles(optsOn))
	}
}

// TestAuthorizationAndDataScopeHardening 验证越权防护、DataScope、文件 URL 鉴权、存储引用保护与任务 panic 恢复。
func TestAuthorizationAndDataScopeHardening(t *testing.T) {
	freshDB(t)
	tmpDir := t.TempDir()
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["job"] = true
		cfg.Storage.LocalDir = tmpDir
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 创建一个仅限本部门（dept=101）的角色，含用户管理与角色分配权限（不含 system:user:viewSensitive、files:file:download）
	var mgrRole, targetRole idResult
	admin.ok("POST", "/system/roles", map[string]any{"code": "dept_mgr", "name": "Dept Manager", "status": 1}, &mgrRole)
	admin.ok("PUT", "/system/roles/"+mgrRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1101", "1102", "1103", "1104", "1105", "1108", "1200", "1201", "1205", "4100", "4101"},
	}, nil)
	admin.ok("PUT", "/system/roles/"+mgrRole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, nil)

	admin.ok("POST", "/system/roles", map[string]any{"code": "staff_role", "name": "Staff", "status": 1}, &targetRole)

	var mgrID, inScopeID, outScopeID idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "mgr101", "password": "Password1", "nickname": "Mgr101",
		"deptId": "101", "status": 1, "roleIds": []string{mgrRole.ID},
	}, &mgrID)
	admin.ok("POST", "/system/users", map[string]any{
		"username": "in101", "password": "Password1", "nickname": "In101", "phone": "+14155550123",
		"deptId": "101", "status": 1, "roleIds": []string{targetRole.ID},
	}, &inScopeID)
	admin.ok("POST", "/system/users", map[string]any{
		"username": "out102", "password": "Password1", "nickname": "Out102", "phone": "+14155550188",
		"deptId": "102", "status": 1, "roleIds": []string{targetRole.ID},
	}, &outScopeID)

	mgr := newClient(t, srv)
	mgr.login("", "mgr101", "Password1")

	// 1. role/users: ListUsers 必须对无 viewSensitive 权限的查看者脱敏手机号
	var roleUsers struct {
		Items []struct {
			Username string `json:"username"`
			Phone    string `json:"phone"`
		} `json:"items"`
	}
	mgr.ok("GET", "/system/roles/"+targetRole.ID+"/users?assigned=true", nil, &roleUsers)
	if len(roleUsers.Items) != 1 || roleUsers.Items[0].Username != "in101" || roleUsers.Items[0].Phone != "+141****0123" {
		t.Fatalf("expected scoped & masked role user, got %+v", roleUsers.Items)
	}

	// 2. role/users: UnassignUsers 必须受 DataScope 约束，不能取消数据范围外用户 out102 的角色
	mgr.ok("POST", "/system/roles/"+targetRole.ID+"/users/unassign", map[string]any{"ids": []string{outScopeID.ID}}, nil)
	var adminRoleUsers page
	admin.ok("GET", "/system/roles/"+targetRole.ID+"/users?assigned=true", nil, &adminRoleUsers)
	if adminRoleUsers.Total != 2 {
		t.Fatalf("out-of-scope user must remain assigned to staff_role, got total=%d", adminRoleUsers.Total)
	}

	// 3. user.Service: 部门管理员不能向数据范围外（dept=102）创建用户，且不能修改自己的角色/部门
	mgr.fail("POST", "/system/users", map[string]any{
		"username": "crossdept", "password": "Password1", "nickname": "X",
		"deptId": "102", "status": 1, "roleIds": []string{},
	}, 403, 40300)
	mgr.fail("PUT", "/system/users/"+mgrID.ID, map[string]any{
		"nickname": "Mgr101", "deptId": "101", "status": 1, "roleIds": []string{mgrRole.ID, targetRole.ID},
	}, 403, 40300)

	// 赋予 all 数据范围后仍不能操作拥有内置 super_admin 角色的用户 (id=1)
	admin.ok("PUT", "/system/roles/"+mgrRole.ID+"/data-scope", map[string]any{"dataScope": "all"}, nil)
	mgr.fail("PUT", "/system/users/1/status", map[string]any{"status": 2}, 403, 40300)
	mgr.fail("POST", "/system/roles/"+targetRole.ID+"/users", map[string]any{"ids": []string{"1"}}, 403, 40300)
	mgr.fail("POST", "/system/roles/"+targetRole.ID+"/users/unassign", map[string]any{"ids": []string{"1"}}, 403, 40300)

	// 4. file: admin 上传普通文件；mgr 虽具 DataScope:all 但缺少 files:file:download，调用 GET /files/:id/url 必须统一返回 40400（消除存在性侧信道）
	uploadFile := func(c *client, filename string, data []byte, bizType string) string {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write(data)
		if bizType != "" {
			_ = mw.WriteField("bizType", bizType)
		}
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, c.base+"/files", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+c.token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var env envelope
		_ = json.Unmarshal(raw, &env)
		if res.StatusCode != 200 || env.Code != 0 {
			t.Fatalf("upload failed: %d %s", res.StatusCode, raw)
		}
		var dto struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(env.Data, &dto)
		return dto.ID
	}

	adminFileID := uploadFile(admin, "secret.txt", []byte("top secret"), "general")
	mgrOwnFileID := uploadFile(mgr, "mine.txt", []byte("my own file"), "general")
	// mgr 访问他人普通文件无 files:file:download -> 统一返回 40400 消除存在性侧信道
	mgr.fail("GET", "/files/"+adminFileID+"/url", nil, 404, 40400)
	// mgr 访问本人上传的文件 -> 允许 200
	mgr.ok("GET", "/files/"+mgrOwnFileID+"/url", nil, nil)

	// 5. 存储引用保护：新建本地存储设为默认并上传文件 -> 切回原默认后，仍被文件引用的存储不可删除
	var st2 idResult
	admin.ok("POST", "/storages", map[string]any{
		"name": "Local2", "driver": "local", "basePath": tmpDir, "isDefault": true, "status": 1,
	}, &st2)
	_ = uploadFile(admin, "on_st2.txt", []byte("bound to st2"), "general")
	admin.ok("PUT", "/storages/1", map[string]any{
		"name": "本地存储", "driver": "local", "basePath": "./uploads", "isDefault": true, "status": 1,
	}, nil)
	admin.fail("DELETE", "/storages/"+st2.ID, nil, 400, 40001)

	// 6. 定时任务 panic 恢复：注册会 panic 的处理器，立即执行不得崩溃进程并写入失败日志
	job.Register("test.panic_recovery", "Test panic recovery", func(_ context.Context, _ *app.App, _ string) (string, error) {
		panic("boom in job")
	})
	t.Cleanup(func() { job.Unregister("test.panic_recovery") })
	var jid idResult
	admin.ok("POST", "/monitor/jobs", map[string]any{
		"name": "PanicJob", "handler": "test.panic_recovery", "cronExpr": "0 0 1 1 *", "status": 2,
	}, &jid)
	var runLog struct {
		Status  int16  `json:"status"`
		Message string `json:"message"`
	}
	admin.ok("POST", "/monitor/jobs/"+jid.ID+"/run", nil, &runLog)
	if runLog.Status != 2 || !strings.Contains(runLog.Message, "panic: boom in job") {
		t.Fatalf("expected recovered panic log, got %+v", runLog)
	}
}

// TestMultiTenantNewModulesIsolation 验证多租户开启（Tenant.Enabled=true）时，
// post / file / notice / message / notify / mfa / role-users 的跨租户严格隔离，以及平台专属接口拒绝非平台租户访问。
func TestMultiTenantNewModulesIsolation(t *testing.T) {
	freshDB(t)
	tmpDir := t.TempDir()
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
		cfg.Storage.LocalDir = tmpDir
		cfg.Features["notice"] = true
		cfg.Features["message"] = true
		cfg.Features["notify"] = true
		cfg.Features["mfa"] = true
		cfg.Features["job"] = true
		cfg.Features["server-monitor"] = true
	})
	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 创建一个涵盖所有非平台业务模块权限的套餐（含岗位/文件/公告/站内信/通知日志/MFA）
	var pkg idResult
	plat.ok("POST", "/tenant/packages", map[string]any{
		"name":   "FullTenantPkg",
		"status": 1,
		"permissionIds": []string{
			"1000", "1100", "1101", "1102", "1103", "1104", "1109", "1200", "1201", "1202", "1205",
			"1600", "1601", "1602", "1603", "1604", // posts
			"4000", "4100", "4101", "4102", "4103", // files
			"5000", "5100", "5101", "5102", "5103", "5104", // notice
			"5200", "5201", "5202", // message
			"5300", "5301", "5302", "5303", // notify templates
			"5400", "5401", "5402", "5403", // notify channels
			"5500", "5501", // notify logs & send
		},
	}, &pkg)

	var alphaID, betaID idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "alpha", "name": "Alpha", "packageId": pkg.ID, "status": 1,
		"adminUsername": "aadmin", "adminPassword": "Password1",
	}, &alphaID)
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "beta", "name": "Beta", "packageId": pkg.ID, "status": 1,
		"adminUsername": "badmin", "adminPassword": "Password1",
	}, &betaID)

	alpha := newClient(t, srv)
	alpha.login("alpha", "aadmin", "Password1")
	beta := newClient(t, srv)
	beta.login("beta", "badmin", "Password1")

	// 1. 岗位跨租户隔离
	var aPost idResult
	alpha.ok("POST", "/system/posts", map[string]any{"code": "eng", "name": "Alpha Eng", "status": 1}, &aPost)
	beta.fail("GET", "/system/posts/"+aPost.ID, nil, 404, 40400)
	beta.ok("POST", "/system/posts", map[string]any{"code": "eng", "name": "Beta Eng", "status": 1}, nil) // 同编码互不冲突

	// 2. 公告跨租户隔离
	var aNotice idResult
	alpha.ok("POST", "/message/notices", map[string]any{
		"title": "Alpha Secret Notice", "noticeType": "notice", "content": "alpha only", "status": 1,
	}, &aNotice)
	beta.fail("GET", "/message/notices/"+aNotice.ID, nil, 404, 40400)
	var betaPub struct {
		Total int `json:"total"`
	}
	beta.ok("GET", "/message/notices/published", nil, &betaPub)
	if betaPub.Total != 0 {
		t.Fatalf("beta must not see alpha notices, got total=%d", betaPub.Total)
	}

	// 3. 站内信跨租户隔离：beta 不能给 alpha 用户发消息
	alphaMe := alpha.me()
	beta.fail("POST", "/message/inbox", map[string]any{
		"userIds": []string{alphaMe.User.ID}, "title": "Cross", "content": "Tenant",
	}, 400, 40000)

	// 4. 通知模板、渠道与发送日志跨租户隔离
	var aTplID, aChID idResult
	alpha.ok("POST", "/notify/templates", map[string]any{
		"code": "alpha_only_tpl", "locale": "zh-CN", "channelType": "sms",
		"name": "Alpha Only", "content": "Alpha {{msg}}", "signName": "Alpha", "providerTemplateId": "SMS_A", "status": 1,
	}, &aTplID)
	alpha.ok("POST", "/notify/channels", map[string]any{
		"code": "alpha_console_sms", "name": "Alpha SMS", "channelType": "sms",
		"driver": "console", "isDefault": true, "status": 1,
	}, &aChID)
	beta.fail("DELETE", "/notify/templates/"+aTplID.ID, nil, 404, 40400)
	beta.fail("DELETE", "/notify/channels/"+aChID.ID, nil, 404, 40400)
	alpha.ok("POST", "/notify/send", map[string]any{
		"templateCode": "auth_verify_email", "locale": "en-US",
		"recipient": "a@alpha.example.com", "vars": map[string]string{"code": "111222", "minutes": "5"},
	}, nil)
	var betaLogs page
	beta.ok("GET", "/notify/logs", nil, &betaLogs)
	if betaLogs.Total != 0 {
		t.Fatalf("beta must not see alpha notify logs, got total=%d", betaLogs.Total)
	}

	// 5. 文件跨租户隔离
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "alpha.txt")
	_, _ = fw.Write([]byte("alpha file"))
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, alpha.base+"/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+alpha.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var env envelope
	_ = json.Unmarshal(raw, &env)
	var fDTO struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(env.Data, &fDTO)
	beta.fail("GET", "/files/"+fDTO.ID+"/url", nil, 404, 40400)
	beta.fail("DELETE", "/files/"+fDTO.ID, nil, 404, 40400)

	// 6. MFA 跨租户隔离：beta 不能重置 alpha 用户 MFA
	beta.fail("POST", "/system/users/"+alphaMe.User.ID+"/mfa/reset", nil, 404, 40400)

	// 7. 平台专属接口及未包含在套餐中的租户管理接口（字典管理 1500、存储配置 4200）拒绝未授权租户访问（40300）
	beta.fail("POST", "/tenant/tenants/"+alphaID.ID+"/impersonate", nil, 403, 40300)
	beta.fail("GET", "/tenant/tenants", nil, 403, 40300)
	beta.fail("GET", "/system/dict-types", nil, 403, 40300)
	beta.fail("GET", "/system/permissions", nil, 403, 40300)
	beta.fail("GET", "/storages", nil, 403, 40300)
	beta.fail("GET", "/monitor/jobs", nil, 403, 40300)
	beta.fail("GET", "/monitor/server", nil, 403, 40300)

	// 8. 平台停用 alpha 租户后，alpha 的既有会话立即被吊销（后续即便重新启用旧令牌也不可复用）
	plat.ok("PUT", "/tenant/tenants/"+alphaID.ID, map[string]any{
		"name": "Alpha", "packageId": pkg.ID, "status": 2,
	}, nil)
	alpha.fail("GET", "/auth/me", nil, 401, 40102)
}

// TestRoleEscalationAndCacheMonitorSecurity 验证子管理员防自我提权/防越权赋权/防关闭自身 requireMfa，
// 以及缓存监控列表屏蔽敏感能力令牌与禁止删除安全/版本控制键。
func TestRoleEscalationAndCacheMonitorSecurity(t *testing.T) {
	freshDB(t)
	srv, a := newServerWithApp(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
		cfg.Features["server-monitor"] = true
	})
	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 1. 缓存监控安全：能力令牌键绝不出现在列表中，且版本键/任务键/票据键均禁止手动删除
	ctx := context.Background()
	_ = a.Cache.Set(ctx, "file:ticket:secret-hash", "payload", time.Minute)
	_ = a.Cache.Set(ctx, "mfa:login:secret-hash", "payload", time.Minute)
	_ = a.Cache.Set(ctx, "oauth:state:secret-hash", "payload", time.Minute)
	_ = a.Cache.Set(ctx, "captcha:cap123", "1234", time.Minute)
	_ = a.Cache.Set(ctx, "auth:vcode:1:register:a@b.com", "123456", time.Minute)
	_ = a.Cache.Set(ctx, "permver:1", "2", time.Minute)
	_ = a.Cache.Set(ctx, "cfgver:global", "2", time.Minute)
	_ = a.Cache.Set(ctx, "tenantver:code", "2", time.Minute)
	_ = a.Cache.Set(ctx, "job:running:1", "1", time.Minute)

	var cacheKeys []struct {
		Key string `json:"key"`
	}
	plat.fail("GET", "/monitor/cache/keys?limit=201", nil, 400, 40000)
	plat.ok("GET", "/monitor/cache/keys?limit=200", nil, &cacheKeys)
	for _, k := range cacheKeys {
		for _, forbidden := range []string{"file:ticket:", "mfa:", "oauth:state:", "captcha:", "auth:vcode:"} {
			if strings.HasPrefix(k.Key, forbidden) {
				t.Fatalf("sensitive cache key leaked in /monitor/cache/keys: %s", k.Key)
			}
		}
	}
	for _, key := range []string{
		"permver:1", "cfgver:global", "tenantver:code", "job:running:1",
		"file:ticket:secret-hash", "oauth:state:secret-hash", "captcha:cap123", "mfa:login:secret-hash",
	} {
		plat.fail("DELETE", "/monitor/cache/keys?key="+key, nil, 400, 40001)
	}

	// 2. 子管理员角色防提权：创建租户 + 子管理员角色（dept 范围，含角色管理与用户编辑权限，不含 system:user:delete 1104）
	var tenID idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "secorg", "name": "Sec Org", "packageId": "1", "status": 1,
		"adminUsername": "sadmin", "adminPassword": "Password1",
	}, &tenID)
	tAdmin := newClient(t, srv)
	tAdmin.login("secorg", "sadmin", "Password1")

	var depts []node
	tAdmin.ok("GET", "/system/depts", nil, &depts)
	rootDeptID := depts[0].ID

	var subRole, highRole, lowRole idResult
	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "sub_mgr", "name": "Sub Mgr", "status": 1}, &subRole)
	tAdmin.ok("PUT", "/system/roles/"+subRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1101", "1102", "1103", "1200", "1201", "1203", "1205"},
	}, nil)
	tAdmin.ok("PUT", "/system/roles/"+subRole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, nil)

	// highRole 拥有超出 sub_mgr 的权限（1104 delete）与 DataScope=all
	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "high_ops", "name": "High Ops", "status": 1}, &highRole)
	tAdmin.ok("PUT", "/system/roles/"+highRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1101", "1104"},
	}, nil)
	tAdmin.ok("PUT", "/system/roles/"+highRole.ID+"/data-scope", map[string]any{"dataScope": "all"}, nil)

	// lowRole 权限为空、范围 self，sub_mgr 可管理但不可为其授予超出自身范围的权限或数据范围
	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "low_staff", "name": "Low Staff", "status": 1}, &lowRole)

	var subUserID, peerID idResult
	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "submgr", "password": "Password1", "nickname": "Sub Mgr",
		"deptId": rootDeptID, "status": 1, "roleIds": []string{subRole.ID},
	}, &subUserID)
	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "peer1", "password": "Password1", "nickname": "Peer",
		"deptId": rootDeptID, "status": 1, "roleIds": []string{lowRole.ID},
	}, &peerID)

	sub := newClient(t, srv)
	sub.login("secorg", "submgr", "Password1")

	// (a) 禁止非超管通过 AssignUsers / UnassignUsers 操作自身
	sub.fail("POST", "/system/roles/"+lowRole.ID+"/users", map[string]any{"ids": []string{subUserID.ID}}, 403, 40300)
	sub.fail("POST", "/system/roles/"+subRole.ID+"/users/unassign", map[string]any{"ids": []string{subUserID.ID}}, 403, 40300)

	// (b) 禁止将高权角色 highRole 分配给他人（经 AssignUsers 或 user.Update）
	sub.fail("POST", "/system/roles/"+highRole.ID+"/users", map[string]any{"ids": []string{peerID.ID}}, 403, 40300)
	sub.fail("PUT", "/system/users/"+peerID.ID, map[string]any{
		"nickname": "Peer", "deptId": rootDeptID, "status": 1, "roleIds": []string{highRole.ID},
	}, 403, 40300)

	// (c) 禁止修改自身所属角色，且禁止将 lowRole 的权限或数据范围提权超出自身
	sub.fail("PUT", "/system/roles/"+subRole.ID, map[string]any{
		"code": "sub_mgr", "name": "Hacked", "status": 1,
	}, 403, 40300)
	sub.fail("PUT", "/system/roles/"+subRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100"},
	}, 403, 40300)
	sub.fail("PUT", "/system/roles/"+lowRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1104"},
	}, 403, 40300)
	sub.fail("PUT", "/system/roles/"+lowRole.ID+"/data-scope", map[string]any{
		"dataScope": "all",
	}, 403, 40300)

	// (d) 租户管理员持有 requireMfa=true 的自身角色时，不可自行将 requireMfa 关闭为 false
	var rolesResp struct {
		Items []struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		} `json:"items"`
	}
	tAdmin.ok("GET", "/system/roles", nil, &rolesResp)
	var tenantAdminRoleID string
	for _, r := range rolesResp.Items {
		if r.Code == "tenant_admin" {
			tenantAdminRoleID = r.ID
		}
	}
	if tenantAdminRoleID == "" {
		t.Fatal("tenant_admin role not found")
	}
	// 开启 requireMfa=true 允许，但开启后 tenant_admin 不可自行改为 false
	tAdmin.ok("PUT", "/system/roles/"+tenantAdminRoleID, map[string]any{
		"code": "tenant_admin", "name": "租户管理员", "status": 1, "requireMfa": true,
	}, nil)
	tAdmin.fail("PUT", "/system/roles/"+tenantAdminRoleID, map[string]any{
		"code": "tenant_admin", "name": "租户管理员", "status": 1, "requireMfa": false,
	}, 403, 40300)

	// (e) 租户管理员持有非内置 requireMfa=true 角色时，同样禁止通过停用（status=2）或关闭 requireMfa 绕过强制 MFA
	var taMfaRole, taUser2 idResult
	tAdmin.ok("POST", "/system/roles", map[string]any{
		"code": "ta_mfa_extra", "name": "TA MFA Extra", "status": 1, "requireMfa": true,
	}, &taMfaRole)
	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "sadmin2", "password": "Password1", "nickname": "Sec Admin 2",
		"deptId": rootDeptID, "status": 1, "roleIds": []string{tenantAdminRoleID, taMfaRole.ID},
	}, &taUser2)
	tAdmin2 := newClient(t, srv)
	tAdmin2.login("secorg", "sadmin2", "Password1")
	tAdmin2.fail("PUT", "/system/roles/"+taMfaRole.ID, map[string]any{
		"code": "ta_mfa_extra", "name": "TA MFA Extra", "status": 2, "requireMfa": true,
	}, 403, 40300)
	tAdmin2.fail("PUT", "/system/roles/"+taMfaRole.ID, map[string]any{
		"code": "ta_mfa_extra", "name": "TA MFA Extra", "status": 1, "requireMfa": false,
	}, 403, 40300)
	// 保持启用且 requireMfa=true 修改名称仍允许
	tAdmin2.ok("PUT", "/system/roles/"+taMfaRole.ID, map[string]any{
		"code": "ta_mfa_extra", "name": "TA MFA Extra Renamed", "status": 1, "requireMfa": true,
	}, nil)

	// (f) DataScope 子集防越权（叶子部门 dept -> dept_and_child、custom -> dept、跨部门共享角色修改）、
	//     GuardTargetUsers 自定义高权角色防护、以及停用自身角色禁止自启
	var deptA, deptB idResult
	tAdmin.ok("POST", "/system/depts", map[string]any{"parentId": rootDeptID, "name": "Leaf Dept A", "status": 1}, &deptA)
	tAdmin.ok("POST", "/system/depts", map[string]any{"parentId": rootDeptID, "name": "Leaf Dept B", "status": 1}, &deptB)

	var leafMgrRole, customMgrRole, sharedRole, deptARole, dormantSelfRole idResult
	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "leaf_mgr", "name": "Leaf Mgr", "status": 1}, &leafMgrRole)
	tAdmin.ok("PUT", "/system/roles/"+leafMgrRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1101", "1102", "1103", "1105", "1200", "1201", "1203", "1205"},
	}, nil)
	tAdmin.ok("PUT", "/system/roles/"+leafMgrRole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, nil)

	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "custom_mgr", "name": "Custom Mgr", "status": 1}, &customMgrRole)
	tAdmin.ok("PUT", "/system/roles/"+customMgrRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1200", "1201", "1203", "1205"},
	}, nil)
	tAdmin.ok("PUT", "/system/roles/"+customMgrRole.ID+"/data-scope", map[string]any{
		"dataScope": "custom", "deptIds": []string{deptA.ID},
	}, nil)

	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "shared_low", "name": "Shared Low", "status": 1}, &sharedRole)
	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "depta_low", "name": "DeptA Low", "status": 1}, &deptARole)
	tAdmin.ok("POST", "/system/roles", map[string]any{"code": "dormant_self", "name": "Dormant Self", "status": 1}, &dormantSelfRole)

	var leafMgrUser, customMgrUser, peerA, peerB, highPeerA idResult
	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "leafmgr", "password": "Password1", "nickname": "Leaf Mgr",
		"deptId": deptA.ID, "status": 1, "roleIds": []string{leafMgrRole.ID, dormantSelfRole.ID},
	}, &leafMgrUser)
	// 停用 leafMgrUser 持有的 dormantSelfRole（该角色留在 sys_user_role 中，但不在 snap.RoleCodes 中）
	tAdmin.ok("PUT", "/system/roles/"+dormantSelfRole.ID, map[string]any{
		"code": "dormant_self", "name": "Dormant Self", "status": 2,
	}, nil)

	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "custommgr", "password": "Password1", "nickname": "Custom Mgr",
		"deptId": deptA.ID, "status": 1, "roleIds": []string{customMgrRole.ID},
	}, &customMgrUser)
	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "peera", "password": "Password1", "nickname": "Peer A",
		"deptId": deptA.ID, "status": 1, "roleIds": []string{deptARole.ID},
	}, &peerA)
	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "peerb", "password": "Password1", "nickname": "Peer B",
		"deptId": deptB.ID, "status": 1, "roleIds": []string{sharedRole.ID},
	}, &peerB)
	tAdmin.ok("POST", "/system/users", map[string]any{
		"username": "highpeera", "password": "Password1", "nickname": "High Peer A",
		"deptId": deptA.ID, "status": 1, "roleIds": []string{highRole.ID},
	}, &highPeerA)

	leafCli := newClient(t, srv)
	leafCli.login("secorg", "leafmgr", "Password1")
	customCli := newClient(t, srv)
	customCli.login("secorg", "custommgr", "Password1")

	// (f1) 叶子部门 dept 角色无 child 也不允许升格为 dept_and_child
	leafCli.fail("PUT", "/system/roles/"+deptARole.ID+"/data-scope", map[string]any{"dataScope": "dept_and_child"}, 403, 40300)
	// 同部门角色设为 dept 允许
	leafCli.ok("PUT", "/system/roles/"+deptARole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, nil)

	// (f2) custom 范围操作者不允许升格为 dept 或 dept_and_child
	customCli.fail("PUT", "/system/roles/"+deptARole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, 403, 40300)
	customCli.fail("PUT", "/system/roles/"+deptARole.ID+"/data-scope", map[string]any{"dataScope": "dept_and_child"}, 403, 40300)

	// (f3) 跨部门共享角色（已分配给 Dept B 的 peerb）禁止被 Dept A 子管理员修改数据范围、权限或基础信息
	leafCli.fail("PUT", "/system/roles/"+sharedRole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, 403, 40300)
	leafCli.fail("PUT", "/system/roles/"+sharedRole.ID+"/permissions", map[string]any{"permissionIds": []string{"1000", "1100"}}, 403, 40300)
	leafCli.fail("PUT", "/system/roles/"+sharedRole.ID, map[string]any{"code": "shared_low", "name": "Tampered", "status": 2}, 403, 40300)

	// (f4) GuardTargetUsers：禁止低权子管理员重置/修改/停用同部门持有更高自定义角色（highRole）的同伴
	leafCli.fail("PUT", "/system/users/"+highPeerA.ID+"/password", map[string]any{"password": "NewPassword1"}, 403, 40300)
	leafCli.fail("PUT", "/system/users/"+highPeerA.ID, map[string]any{
		"nickname": "Pwned", "deptId": deptA.ID, "status": 1, "roleIds": []string{deptARole.ID},
	}, 403, 40300)
	leafCli.fail("PUT", "/system/users/"+highPeerA.ID+"/status", map[string]any{"status": 2}, 403, 40300)
	// 而同部门低权同伴 peerA 可以正常重置密码
	leafCli.ok("PUT", "/system/users/"+peerA.ID+"/password", map[string]any{"password": "PeerNewPwd1"}, nil)

	// (f5) 禁止通过 role.Update 重新启用或修改自己持有的已停用角色（sys_user_role 存在但不在 snap.RoleCodes 中）
	leafCli.fail("PUT", "/system/roles/"+dormantSelfRole.ID, map[string]any{
		"code": "dormant_self", "name": "Dormant Self", "status": 1,
	}, 403, 40300)
	leafCli.fail("PUT", "/system/roles/"+dormantSelfRole.ID+"/permissions", map[string]any{"permissionIds": []string{"1000"}}, 403, 40300)
	leafCli.fail("PUT", "/system/roles/"+dormantSelfRole.ID+"/data-scope", map[string]any{"dataScope": "dept"}, 403, 40300)
}
