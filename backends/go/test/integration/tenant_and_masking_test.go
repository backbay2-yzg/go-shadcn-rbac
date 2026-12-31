package integration

import (
	"strings"
	"testing"
	"time"

	"rbac/server/internal/config"
)

func TestTenantEnhancementsAndMasking(t *testing.T) {
	freshDB(t)
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
		cfg.Features["job"] = true
		cfg.Features["message"] = true
	})
	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 1. 验证租户品牌参数暴露在 /public/config
	var pubCfg struct {
		Params map[string]string `json:"params"`
	}
	plat.ok("GET", "/public/config", nil, &pubCfg)
	if _, ok := pubCfg.Params["sys.app.logo"]; !ok {
		t.Fatalf("expected sys.app.logo in public config params: %+v", pubCfg.Params)
	}

	// 2. 创建 3 天后到期的租户并测试平台视角切换 + 到期提醒任务
	exp := time.Now().UTC().Add(72 * time.Hour).Format(time.RFC3339)
	var ten idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code":          "brandco",
		"name":          "Brand Co",
		"packageId":     "1",
		"status":        1,
		"expireAt":      exp,
		"adminUsername": "badmin",
		"adminPassword": "Password1",
	}, &ten)

	// 平台管理员切换至 brandco 视角
	var impTokens struct {
		AccessToken string `json:"accessToken"`
	}
	plat.ok("POST", "/tenant/tenants/"+ten.ID+"/impersonate", nil, &impTokens)
	if impTokens.AccessToken == "" {
		t.Fatal("expected accessToken from impersonate")
	}
	impClient := newClient(t, srv)
	impClient.token = impTokens.AccessToken
	var impMe struct {
		Tenant struct {
			Code string `json:"code"`
		} `json:"tenant"`
	}
	impClient.ok("GET", "/auth/me", nil, &impMe)
	if impMe.Tenant.Code != "brandco" {
		t.Fatalf("expected impersonated tenant brandco, got %s", impMe.Tenant.Code)
	}

	// 运行 tenant.expireRemind 定时任务 -> brandco 管理员收到站内信提醒
	var remJob idResult
	plat.ok("POST", "/monitor/jobs", map[string]any{
		"name":     "Tenant Expiry Reminder",
		"handler":  "tenant.expireRemind",
		"cronExpr": "0 9 * * *",
		"param":    "7",
		"status":   1,
	}, &remJob)
	plat.ok("POST", "/monitor/jobs/"+remJob.ID+"/run", nil, nil)

	var inbox struct {
		Total int `json:"total"`
		Items []struct {
			Title string `json:"title"`
		} `json:"items"`
	}
	impClient.ok("GET", "/message/inbox", nil, &inbox)
	if inbox.Total == 0 || !strings.Contains(inbox.Items[0].Title, "Brand Co") {
		t.Fatalf("expected expiry reminder inbox message, got %+v", inbox)
	}

	// 3. 测试 3.7 展示脱敏：在 brandco 下创建带手机号/邮箱的目标用户与无 viewSensitive 权限的查看者
	var targetUser idResult
	impClient.ok("POST", "/system/users", map[string]any{
		"username": "vipmember", "password": "Password1", "nickname": "VIP",
		"email": "vipmember@example.com", "phone": "+14155550199", "status": 1, "roleIds": []string{},
	}, &targetUser)

	// 创建含 system:user:list/query/update（不含 system:user:viewSensitive）的角色
	var maskedRole idResult
	impClient.ok("POST", "/system/roles", map[string]any{
		"code": "masked_viewer", "name": "Masked Viewer", "status": 1,
	}, &maskedRole)
	impClient.ok("PUT", "/system/roles/"+maskedRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1101", "1103"},
	}, nil)
	impClient.ok("PUT", "/system/roles/"+maskedRole.ID+"/data-scope", map[string]any{
		"dataScope": "all",
	}, nil)
	impClient.ok("POST", "/system/users", map[string]any{
		"username": "viewer1", "password": "Password1", "nickname": "Viewer",
		"status": 1, "roleIds": []string{maskedRole.ID},
	}, nil)

	viewer := newClient(t, srv)
	viewer.login("brandco", "viewer1", "Password1")
	var gotMasked struct {
		Email string `json:"email"`
		Phone string `json:"phone"`
	}
	viewer.ok("GET", "/system/users/"+targetUser.ID, nil, &gotMasked)
	if gotMasked.Email != "v***@example.com" || gotMasked.Phone != "+141****0199" {
		t.Fatalf("expected masked email & phone, got %+v", gotMasked)
	}

	// 3a. 无 viewSensitive 时不能通过 ?keyword= 探测明文手机号或邮箱，但仍可按用户名/昵称搜索
	var probePhone, probeEmail, probeUser page
	viewer.ok("GET", "/system/users?keyword=5550199", nil, &probePhone)
	viewer.ok("GET", "/system/users?keyword=vipmember@example.com", nil, &probeEmail)
	viewer.ok("GET", "/system/users?keyword=vipmember", nil, &probeUser)
	if probePhone.Total != 0 || probeEmail.Total != 0 || probeUser.Total != 1 {
		t.Fatalf("expected masked search blocked (phone=%d email=%d user=%d)", probePhone.Total, probeEmail.Total, probeUser.Total)
	}

	// 3b. 无 viewSensitive 编辑他人（省略 email/phone 或回传脱敏串）成功且不损坏真实联系方式
	viewer.ok("PUT", "/system/users/"+targetUser.ID, map[string]any{
		"nickname": "VIP Edited", "status": 1, "roleIds": []string{},
	}, nil)
	viewer.ok("PUT", "/system/users/"+targetUser.ID, map[string]any{
		"nickname": "VIP Echoed", "email": "v***@example.com", "phone": "+141****0199", "status": 1, "roleIds": []string{},
	}, nil)
	var verifyIntact struct {
		Nickname string `json:"nickname"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
	}
	impClient.ok("GET", "/system/users/"+targetUser.ID, nil, &verifyIntact)
	if verifyIntact.Nickname != "VIP Echoed" || verifyIntact.Email != "vipmember@example.com" || verifyIntact.Phone != "+14155550199" {
		t.Fatalf("real contact info corrupted after masked edit: %+v", verifyIntact)
	}

	// 3c. 无 viewSensitive 试图篡改或显式清空他人非空 email/phone -> 40300
	viewer.fail("PUT", "/system/users/"+targetUser.ID, map[string]any{
		"nickname": "VIP Tamper", "email": "evil@example.com", "status": 1, "roleIds": []string{},
	}, 403, 40300)
	viewer.fail("PUT", "/system/users/"+targetUser.ID, map[string]any{
		"nickname": "VIP Tamper", "phone": "+14155559999", "status": 1, "roleIds": []string{},
	}, 403, 40300)
	viewer.fail("PUT", "/system/users/"+targetUser.ID, map[string]any{
		"nickname": "VIP Clear Email", "email": "", "status": 1, "roleIds": []string{},
	}, 403, 40300)
	viewer.fail("PUT", "/system/users/"+targetUser.ID, map[string]any{
		"nickname": "VIP Clear Phone", "phone": "", "status": 1, "roleIds": []string{},
	}, 403, 40300)

	// 3d. 租户内非空邮箱（大小写不敏感）与手机号唯一性强制校验，空值允许多个
	impClient.fail("POST", "/system/users", map[string]any{
		"username": "dupemail", "password": "Password1", "nickname": "Dup Email",
		"email": "VIPMEMBER@example.com", "status": 1, "roleIds": []string{},
	}, 409, 40900)
	impClient.fail("POST", "/system/users", map[string]any{
		"username": "dupphone", "password": "Password1", "nickname": "Dup Phone",
		"phone": "+14155550199", "status": 1, "roleIds": []string{},
	}, 409, 40900)
	impClient.ok("POST", "/system/users", map[string]any{
		"username": "emptyc1", "password": "Password1", "nickname": "Empty 1", "status": 1, "roleIds": []string{},
	}, nil)
	impClient.ok("POST", "/system/users", map[string]any{
		"username": "emptyc2", "password": "Password1", "nickname": "Empty 2", "status": 1, "roleIds": []string{},
	}, nil)

	// 赋予 system:user:viewSensitive (1110) 后可见明文
	impClient.ok("PUT", "/system/roles/"+maskedRole.ID+"/permissions", map[string]any{
		"permissionIds": []string{"1000", "1100", "1101", "1103", "1110"},
	}, nil)
	var gotPlain struct {
		Email string `json:"email"`
		Phone string `json:"phone"`
	}
	viewer.ok("GET", "/system/users/"+targetUser.ID, nil, &gotPlain)
	if gotPlain.Email != "vipmember@example.com" || gotPlain.Phone != "+14155550199" {
		t.Fatalf("expected unmasked email & phone with viewSensitive perm, got %+v", gotPlain)
	}
}
