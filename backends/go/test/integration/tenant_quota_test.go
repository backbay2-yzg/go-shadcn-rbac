package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"rbac/server/internal/config"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/module/auth"
)

func TestTenantMaxUsers(t *testing.T) {
	freshDB(t)
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
	})
	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 1. 创建一个账号上限为 2 的套餐
	var pkg idResult
	plat.ok("POST", "/tenant/packages", map[string]any{
		"name":          "QuotaPkg",
		"status":        1,
		"maxUsers":      2,
		"remark":        "max 2 users",
		"permissionIds": []string{"1000", "1100", "1101", "1102", "1103", "1104"},
	}, &pkg)

	// 2. 创建租户（继承套餐 maxUsers=2，初始含 1 个管理员）
	var ten idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code":          "quotacorp",
		"name":          "Quota Corp",
		"packageId":     pkg.ID,
		"status":        1,
		"maxUsers":      0,
		"adminUsername": "qadmin",
		"adminPassword": "Password1",
	}, &ten)

	var tenDTO struct {
		MaxUsers          int `json:"maxUsers"`
		EffectiveMaxUsers int `json:"effectiveMaxUsers"`
		UserCount         int `json:"userCount"`
	}
	plat.ok("GET", "/tenant/tenants/"+ten.ID, nil, &tenDTO)
	if tenDTO.EffectiveMaxUsers != 2 || tenDTO.UserCount != 1 {
		t.Fatalf("expected effectiveMaxUsers=2 userCount=1, got %+v", tenDTO)
	}

	// 3. 租户管理员登录，创建第 2 个用户成功，第 3 个被拦截（40001）
	tc := newClient(t, srv)
	tc.login("quotacorp", "qadmin", "Password1")

	var u2 idResult
	tc.ok("POST", "/system/users", map[string]any{
		"username": "u2", "password": "Password1", "nickname": "U2", "status": 1, "roleIds": []string{},
	}, &u2)
	tc.fail("POST", "/system/users", map[string]any{
		"username": "u3", "password": "Password1", "nickname": "U3", "status": 1, "roleIds": []string{},
	}, 400, 40001)

	// 4. 平台为该租户单独上调覆盖额度为 3 -> 允许创建第 3 个，第 4 个拦截
	plat.ok("PUT", "/tenant/tenants/"+ten.ID, map[string]any{
		"name":      "Quota Corp",
		"packageId": pkg.ID,
		"status":    1,
		"maxUsers":  3,
	}, nil)
	plat.ok("GET", "/tenant/tenants/"+ten.ID, nil, &tenDTO)
	if tenDTO.EffectiveMaxUsers != 3 || tenDTO.UserCount != 2 {
		t.Fatalf("expected effectiveMaxUsers=3 userCount=2, got %+v", tenDTO)
	}

	var u3 idResult
	tc.ok("POST", "/system/users", map[string]any{
		"username": "u3", "password": "Password1", "nickname": "U3", "status": 1, "roleIds": []string{},
	}, &u3)
	tc.fail("POST", "/system/users", map[string]any{
		"username": "u4", "password": "Password1", "nickname": "U4", "status": 1, "roleIds": []string{},
	}, 400, 40001)

	// 5. 删除 1 个用户后释放名额，可再次创建
	tc.ok("DELETE", "/system/users/"+u2.ID, nil, nil)
	tc.ok("POST", "/system/users", map[string]any{
		"username": "u4", "password": "Password1", "nickname": "U4", "status": 1, "roleIds": []string{},
	}, nil)
}

// TestTenantMaxUsersConcurrencyImportAndRegister 验证高并发 POST /system/users、CSV 导入与自助注册严格遵守租户 max_users 行锁配额。
func TestTenantMaxUsersConcurrencyImportAndRegister(t *testing.T) {
	freshDB(t)
	srv, a := newServerWithApp(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
		cfg.Features["notify"] = true
	})
	vTrue := "true"
	if err := db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "security.register.enabled").Update("config_value", &vTrue).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		vFalse := "false"
		_ = db.Raw().Model(&model.SysConfig{}).Where("config_key = ?", "security.register.enabled").Update("config_value", &vFalse).Error
	})

	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 创建上限 3 的租户（初始含 1 个管理员，剩余 2 个名额）
	var ten idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "lockcorp", "name": "Lock Corp", "packageId": "1", "status": 1, "maxUsers": 3,
		"adminUsername": "ladmin", "adminPassword": "Password1",
	}, &ten)

	tc := newClient(t, srv)
	tc.login("lockcorp", "ladmin", "Password1")

	// 1. 并发 6 个 POST /system/users 竞争 2 个名额 -> 严格仅 2 个成功、4 个被 40001 拦截
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		rejected  atomic.Int32
	)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			body, _ := json.Marshal(map[string]any{
				"username": fmt.Sprintf("cu_%d", idx), "password": "Password1",
				"nickname": fmt.Sprintf("CU %d", idx), "status": 1, "roleIds": []string{},
			})
			req, _ := http.NewRequest(http.MethodPost, tc.base+"/system/users", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tc.token)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			raw, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			var env envelope
			_ = json.Unmarshal(raw, &env)
			if res.StatusCode == 200 && env.Code == 0 {
				succeeded.Add(1)
			} else if res.StatusCode == 400 && env.Code == 40001 {
				rejected.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if succeeded.Load() != 2 || rejected.Load() != 4 {
		t.Fatalf("concurrent quota race failed: succeeded=%d rejected=%d (want 2, 4)", succeeded.Load(), rejected.Load())
	}

	// 2. 满额状态下自助注册被 40001 拦截
	pub := newClient(t, srv)
	pub.ok("POST", "/auth/send-code", map[string]any{
		"tenantCode": "lockcorp", "purpose": "register", "channel": "email", "target": "quota_reg@example.com",
	}, nil)
	var tenRow model.Tenant
	if err := db.Raw().Where("code = ?", "lockcorp").First(&tenRow).Error; err != nil {
		t.Fatal(err)
	}
	regCode, ok := auth.PeekVerifyCodeForTest(context.Background(), a.Cache, tenRow.ID, "register", "quota_reg@example.com")
	if !ok {
		t.Fatal("expected verify code in cache")
	}
	pub.fail("POST", "/auth/register", map[string]any{
		"tenantCode": "lockcorp", "username": "reg_over", "password": "Password1",
		"email": "quota_reg@example.com", "verifyCode": regCode,
	}, 400, 40001)

	// 3. 将配额上调到 4（剩余 1 个名额），CSV 导入 3 行 -> 严格 1 行成功、2 行失败
	plat.ok("PUT", "/tenant/tenants/"+ten.ID, map[string]any{
		"name": "Lock Corp", "packageId": "1", "status": 1, "maxUsers": 4,
	}, nil)
	csvBody := "username,nickname,password,phone,email,status,remark\n" +
		"imp_q1,Q1,Pass1234,,,1,\n" +
		"imp_q2,Q2,Pass1234,,,1,\n" +
		"imp_q3,Q3,Pass1234,,,1,\n"
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "quota.csv")
	_, _ = fw.Write([]byte(csvBody))
	_ = mw.Close()
	impReq, _ := http.NewRequest(http.MethodPost, tc.base+"/system/users/import", &buf)
	impReq.Header.Set("Content-Type", mw.FormDataContentType())
	impReq.Header.Set("Authorization", "Bearer "+tc.token)
	impRes, err := http.DefaultClient.Do(impReq)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(impRes.Body)
	_ = impRes.Body.Close()
	var env envelope
	_ = json.Unmarshal(raw, &env)
	var report struct {
		Total     int `json:"total"`
		Succeeded int `json:"succeeded"`
		Failed    int `json:"failed"`
	}
	_ = json.Unmarshal(env.Data, &report)
	if report.Total != 3 || report.Succeeded != 1 || report.Failed != 2 {
		t.Fatalf("expected import quota enforcement 1/3, got %+v", report)
	}
}
