package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"rbac/server/internal/config"
)

func TestDictMultiTenantScoping(t *testing.T) {
	freshDB(t)
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
	})

	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 1. 平台内置系统字典保护：不可删除、不可改编码、不可开放租户覆盖
	plat.fail("DELETE", "/system/dict-types/1", nil, 400, 40001)
	plat.fail("PUT", "/system/dict-types/1", map[string]any{
		"code": "renamed_status", "name": "Renamed", "status": 1, "overridable": false,
	}, 400, 40001)
	plat.fail("PUT", "/system/dict-types/1", map[string]any{
		"code": "sys_common_status", "name": "通用状态", "status": 1, "overridable": true,
	}, 400, 40001)

	// 平台新建一个允许租户覆盖的业务字典 biz_ticket_type（含 2 条启用 + 1 条停用）和一个不可覆盖字典 biz_locked
	var ticketTypeID, lockedTypeID idResult
	plat.ok("POST", "/system/dict-types", map[string]any{
		"code": "biz_ticket_type", "name": "工单分类", "status": 1, "overridable": true, "remark": "可覆盖业务字典",
	}, &ticketTypeID)
	plat.ok("POST", "/system/dict-data", map[string]any{
		"typeCode": "biz_ticket_type", "label": "缺陷", "value": "bug", "tagType": "destructive", "sort": 1, "status": 1,
	}, nil)
	plat.ok("POST", "/system/dict-data", map[string]any{
		"typeCode": "biz_ticket_type", "label": "需求", "value": "feature", "tagType": "default", "sort": 2, "status": 1,
	}, nil)
	plat.ok("POST", "/system/dict-data", map[string]any{
		"typeCode": "biz_ticket_type", "label": "已废弃", "value": "legacy", "tagType": "outline", "sort": 3, "status": 2,
	}, nil)
	plat.ok("POST", "/system/dict-types", map[string]any{
		"code": "biz_locked", "name": "锁定字典", "status": 1, "overridable": false,
	}, &lockedTypeID)

	// 创建两个使用标准套餐（packageId=1）的租户：000026 自动授予 1500..1503
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "alpha", "name": "Alpha", "packageId": "1", "status": 1,
		"adminUsername": "aadmin", "adminPassword": "Password1",
	}, nil)
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "beta", "name": "Beta", "packageId": "1", "status": 1,
		"adminUsername": "badmin", "adminPassword": "Password1",
	}, nil)

	alpha := newClient(t, srv)
	alpha.login("alpha", "aadmin", "Password1")
	beta := newClient(t, srv)
	beta.login("beta", "badmin", "Password1")

	// 2. Alpha 列表应合并看到平台 6 个启用字典（全部 inherited=true）
	type dictTypeItem struct {
		ID          string `json:"id"`
		Code        string `json:"code"`
		Name        string `json:"name"`
		Builtin     bool   `json:"builtin"`
		Overridable bool   `json:"overridable"`
		Inherited   bool   `json:"inherited"`
		Overridden  bool   `json:"overridden"`
	}
	var alphaTypes struct {
		Items []dictTypeItem `json:"items"`
		Total int            `json:"total"`
	}
	alpha.ok("GET", "/system/dict-types?pageSize=50", nil, &alphaTypes)
	if alphaTypes.Total != 6 {
		t.Fatalf("expected 6 inherited platform dict types, got %d", alphaTypes.Total)
	}
	byCode := map[string]dictTypeItem{}
	for _, it := range alphaTypes.Items {
		byCode[it.Code] = it
	}
	if !byCode["sys_common_status"].Builtin || byCode["sys_common_status"].Overridable || !byCode["sys_common_status"].Inherited {
		t.Fatalf("unexpected builtin dict flags: %+v", byCode["sys_common_status"])
	}
	if !byCode["biz_ticket_type"].Overridable || !byCode["biz_ticket_type"].Inherited {
		t.Fatalf("unexpected overridable dict flags: %+v", byCode["biz_ticket_type"])
	}

	// 查看继承字典的明细只返回平台启用项（2 条）且 inherited=true
	var inheritedItems struct {
		Items []struct {
			ID        string `json:"id"`
			Value     string `json:"value"`
			Label     string `json:"label"`
			Inherited bool   `json:"inherited"`
		} `json:"items"`
		Total int `json:"total"`
	}
	alpha.ok("GET", "/system/dict-data?typeCode=biz_ticket_type", nil, &inheritedItems)
	if inheritedItems.Total != 2 || !inheritedItems.Items[0].Inherited {
		t.Fatalf("expected 2 inherited enabled items, got %+v", inheritedItems)
	}

	// 3. 安全护栏：租户不可改删平台字典、不可覆盖内置/不可覆盖字典、不可绕过克隆直接建同编码平台字典
	alpha.fail("DELETE", "/system/dict-types/"+ticketTypeID.ID, nil, 404, 40400)
	alpha.fail("POST", "/system/dict-types/1/override", nil, 400, 40001)
	alpha.fail("POST", "/system/dict-types/"+lockedTypeID.ID+"/override", nil, 400, 40001)
	alpha.fail("POST", "/system/dict-types", map[string]any{
		"code": "sys_common_status", "name": "Fake", "status": 1,
	}, 400, 40001)
	alpha.fail("POST", "/system/dict-types", map[string]any{
		"code": "biz_ticket_type", "name": "Empty", "status": 1,
	}, 400, 40001)

	// 4. Alpha 原子克隆覆盖 biz_ticket_type
	var overrideID idResult
	alpha.ok("POST", "/system/dict-types/"+ticketTypeID.ID+"/override", nil, &overrideID)
	// 重复覆盖返回 40900
	alpha.fail("POST", "/system/dict-types/"+ticketTypeID.ID+"/override", nil, 409, 40900)

	// 克隆瞬间选项立即可用（无空白窗口）
	type optItem struct {
		Label string `json:"label"`
		Value string `json:"value"`
	}
	var alphaOpts, betaOpts []optItem
	alpha.ok("GET", "/system/dicts/biz_ticket_type", nil, &alphaOpts)
	if len(alphaOpts) != 2 {
		t.Fatalf("expected 2 cloned options immediately after override, got %+v", alphaOpts)
	}

	// 已覆盖平台字典不允许修改 code
	alpha.fail("PUT", "/system/dict-types/"+overrideID.ID, map[string]any{
		"code": "biz_ticket_renamed", "name": "Renamed", "status": 1,
	}, 400, 40001)

	// Alpha 向已覆盖字典追加自定义项 vip_support 并修改 bug 标签
	var alphaData struct {
		Items []struct {
			ID        string `json:"id"`
			Value     string `json:"value"`
			Inherited bool   `json:"inherited"`
		} `json:"items"`
		Total int `json:"total"`
	}
	alpha.ok("GET", "/system/dict-data?typeCode=biz_ticket_type", nil, &alphaData)
	if alphaData.Total != 2 || alphaData.Items[0].Inherited {
		t.Fatalf("expected 2 tenant-owned items after override, got %+v", alphaData)
	}
	alpha.ok("PUT", "/system/dict-data/"+alphaData.Items[0].ID, map[string]any{
		"typeCode": "biz_ticket_type", "label": "Alpha 缺陷", "value": "bug", "tagType": "destructive", "sort": 1, "status": 1,
	}, nil)
	alpha.ok("POST", "/system/dict-data", map[string]any{
		"typeCode": "biz_ticket_type", "label": "VIP 专线", "value": "vip_support", "tagType": "secondary", "sort": 3, "status": 1,
	}, nil)

	alpha.ok("GET", "/system/dicts/biz_ticket_type", nil, &alphaOpts)
	beta.ok("GET", "/system/dicts/biz_ticket_type", nil, &betaOpts)
	if len(alphaOpts) != 3 || alphaOpts[0].Label != "Alpha 缺陷" {
		t.Fatalf("unexpected alpha customized options: %+v", alphaOpts)
	}
	if len(betaOpts) != 2 || betaOpts[0].Label != "缺陷" {
		t.Fatalf("beta options must stay untouched platform defaults: %+v", betaOpts)
	}

	// 5. 租户自建纯业务字典与跨租户隔离（同编码互不冲突，互不可改删）
	var alphaCustomID idResult
	alpha.ok("POST", "/system/dict-types", map[string]any{
		"code": "crm_tier", "name": "Alpha 客户等级", "status": 1,
	}, &alphaCustomID)
	alpha.ok("POST", "/system/dict-data", map[string]any{
		"typeCode": "crm_tier", "label": "钻石", "value": "diamond", "sort": 1, "status": 1,
	}, nil)
	beta.fail("DELETE", "/system/dict-types/"+alphaCustomID.ID, nil, 404, 40400)
	beta.ok("POST", "/system/dict-types", map[string]any{
		"code": "crm_tier", "name": "Beta 客户等级", "status": 1,
	}, nil)
	beta.ok("POST", "/system/dict-data", map[string]any{
		"typeCode": "crm_tier", "label": "白银", "value": "silver", "sort": 1, "status": 1,
	}, nil)
	alpha.ok("GET", "/system/dicts/crm_tier", nil, &alphaOpts)
	beta.ok("GET", "/system/dicts/crm_tier", nil, &betaOpts)
	if len(alphaOpts) != 1 || alphaOpts[0].Value != "diamond" || len(betaOpts) != 1 || betaOpts[0].Value != "silver" {
		t.Fatalf("tenant custom dict isolation broken: alpha=%+v beta=%+v", alphaOpts, betaOpts)
	}

	// 6. 删除已覆盖字典后自动恢复继承平台默认
	alpha.ok("DELETE", "/system/dict-types/"+overrideID.ID, nil, nil)
	alpha.ok("GET", "/system/dicts/biz_ticket_type", nil, &alphaOpts)
	if len(alphaOpts) != 2 || alphaOpts[0].Label != "缺陷" {
		t.Fatalf("expected alpha reverted to platform defaults after delete, got %+v", alphaOpts)
	}
}

func TestStorageMultiTenantBYOSAndKeyPrefix(t *testing.T) {
	freshDB(t)
	tmpDir := t.TempDir()

	// 本地模拟 S3 服务，记录 PUT/GET/DELETE 路径以验证 keyPrefix 与跨租户隔离
	var (
		mu      sync.Mutex
		s3Store = map[string][]byte{}
		s3Puts  []string
	)
	mockS3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			s3Store[r.URL.Path] = b
			s3Puts = append(s3Puts, r.URL.Path)
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			b, ok := s3Store[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			delete(s3Store, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer mockS3.Close()

	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
		cfg.Storage.LocalDir = tmpDir
		cfg.Security.AllowPrivateOutbound = true
	})

	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 1. 标准套餐（packageId=1）默认不包含 4200..4203 存储配置权限
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "std", "name": "Standard", "packageId": "1", "status": 1,
		"adminUsername": "sadmin", "adminPassword": "Password1",
	}, nil)
	std := newClient(t, srv)
	std.login("std", "sadmin", "Password1")
	std.fail("GET", "/storages", nil, 403, 40300)

	// 2. 企业套餐显式勾选 4200..4203（验证 platform_only 已解除）
	var entPkg idResult
	plat.ok("POST", "/tenant/packages", map[string]any{
		"name": "EnterpriseBYOS", "status": 1,
		"permissionIds": []string{"4000", "4100", "4101", "4102", "4103", "4200", "4201", "4202", "4203"},
	}, &entPkg)
	var ent1ID, ent2ID idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "ent1", "name": "Enterprise 1", "packageId": entPkg.ID, "status": 1,
		"adminUsername": "e1admin", "adminPassword": "Password1",
	}, &ent1ID)
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "ent2", "name": "Enterprise 2", "packageId": entPkg.ID, "status": 1,
		"adminUsername": "e2admin", "adminPassword": "Password1",
	}, &ent2ID)

	ent1 := newClient(t, srv)
	ent1.login("ent1", "e1admin", "Password1")
	ent2 := newClient(t, srv)
	ent2.login("ent2", "e2admin", "Password1")

	uploadFile := func(c *client, filename string, content []byte) struct {
		ID        string `json:"id"`
		StorageID string `json:"storageId"`
		Driver    string `json:"driver"`
		ObjectKey string `json:"objectKey"`
	} {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write(content)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, c.base+"/files", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+c.token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("upload %s: %v", filename, err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("upload %s status=%d body=%s", filename, res.StatusCode, string(raw))
		}
		var env envelope
		_ = json.Unmarshal(raw, &env)
		var dto struct {
			ID        string `json:"id"`
			StorageID string `json:"storageId"`
			Driver    string `json:"driver"`
			ObjectKey string `json:"objectKey"`
		}
		_ = json.Unmarshal(env.Data, &dto)
		return dto
	}

	// 3. ent1 在配置自有存储前先上传一份历史文件（落入平台 local 存储 id=1）
	beforeContent := []byte("legacy platform file content")
	fileBefore := uploadFile(ent1, "before.txt", beforeContent)
	if fileBefore.StorageID != "1" || fileBefore.Driver != "local" {
		t.Fatalf("expected upload before BYOS to use platform storage 1, got %+v", fileBefore)
	}

	// 4. ent1 初始存储列表仅展示脱敏后的平台兜底项，禁止配置 local，禁止非法 keyPrefix，不可改删平台 id=1
	type storageItem struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Driver    string `json:"driver"`
		IsDefault bool   `json:"isDefault"`
		Inherited bool   `json:"inherited"`
		BasePath  string `json:"basePath"`
		Endpoint  string `json:"endpoint"`
		Bucket    string `json:"bucket"`
		KeyPrefix string `json:"keyPrefix"`
		HasSecret bool   `json:"hasSecret"`
	}
	var stList []storageItem
	ent1.ok("GET", "/storages", nil, &stList)
	if len(stList) != 1 || !stList[0].Inherited || stList[0].BasePath != "" || stList[0].Endpoint != "" || stList[0].Bucket != "" || stList[0].HasSecret {
		t.Fatalf("expected 1 sanitized platform fallback storage, got %+v", stList)
	}
	ent1.fail("POST", "/storages", map[string]any{
		"name": "Evil Local", "driver": "local", "basePath": "/tmp/evil", "isDefault": true, "status": 1,
	}, 400, 40000)
	ent1.fail("POST", "/storages", map[string]any{
		"name": "Bad Prefix", "driver": "s3", "endpoint": mockS3.URL, "bucket": "ent1-bucket",
		"keyPrefix": "../escape", "accessKeyId": "ak1", "secretAccessKey": "sk1", "forcePathStyle": true, "status": 1,
	}, 400, 40000)
	ent1.fail("DELETE", "/storages/1", nil, 404, 40400)

	// 5. ent1 创建自带 S3 存储（含 keyPrefix="/acme/docs/"，自动规范化为 "acme/docs"）并设为默认
	var ent1S3ID idResult
	ent1.ok("POST", "/storages", map[string]any{
		"name": "Ent1 OSS", "driver": "s3", "isDefault": true,
		"endpoint": mockS3.URL, "region": "us-east-1", "bucket": "ent1-bucket",
		"keyPrefix": "/acme/docs/", "accessKeyId": "ak-ent1", "secretAccessKey": "sk-ent1",
		"forcePathStyle": true, "status": 1,
	}, &ent1S3ID)

	ent1.ok("GET", "/storages", nil, &stList)
	if len(stList) != 1 || stList[0].Inherited || stList[0].KeyPrefix != "acme/docs" || !stList[0].HasSecret {
		t.Fatalf("expected ent1 own active S3 without platform fallback, got %+v", stList)
	}

	// 上传新文件 -> 命中 mockS3 且 objectKey 固化包含 acme/docs/t/<ent1ID>/
	fileAfter := uploadFile(ent1, "after.txt", []byte("byos s3 payload"))
	if fileAfter.StorageID != ent1S3ID.ID || fileAfter.Driver != "s3" || !strings.HasPrefix(fileAfter.ObjectKey, "acme/docs/t/"+ent1ID.ID+"/") {
		t.Fatalf("expected S3 upload with keyPrefix, got %+v", fileAfter)
	}
	var afterURL struct {
		URL string `json:"url"`
	}
	ent1.ok("GET", "/files/"+fileAfter.ID+"/url", nil, &afterURL)
	if !strings.Contains(afterURL.URL, "/ent1-bucket/acme/docs/t/"+ent1ID.ID+"/") {
		t.Fatalf("expected presigned URL with bucket + keyPrefix, got %q", afterURL.URL)
	}

	// 6. 历史平台文件在切换 BYOS 后依然必须能正常生成票据并下载（验证双源 driverByID）
	var beforeURL struct {
		URL string `json:"url"`
	}
	ent1.ok("GET", "/files/"+fileBefore.ID+"/url", nil, &beforeURL)
	resBefore, err := http.Get(srv.URL + beforeURL.URL)
	if err != nil {
		t.Fatalf("download historical platform file: %v", err)
	}
	gotBefore, _ := io.ReadAll(resBefore.Body)
	_ = resBefore.Body.Close()
	if resBefore.StatusCode != 200 || !bytes.Equal(gotBefore, beforeContent) {
		t.Fatalf("historical platform file broken after BYOS switch: status=%d body=%q", resBefore.StatusCode, string(gotBefore))
	}

	// 7. 修改 keyPrefix 为 acme/v2：旧文件 objectKey 不变仍可读，新上传走 acme/v2
	ent1.ok("PUT", "/storages/"+ent1S3ID.ID, map[string]any{
		"name": "Ent1 OSS", "driver": "s3", "isDefault": true,
		"endpoint": mockS3.URL, "region": "us-east-1", "bucket": "ent1-bucket",
		"keyPrefix": "acme/v2", "accessKeyId": "ak-ent1", "secretAccessKey": "",
		"forcePathStyle": true, "status": 1,
	}, nil)
	ent1.ok("GET", "/files/"+fileAfter.ID+"/url", nil, &afterURL)
	if !strings.Contains(afterURL.URL, "/ent1-bucket/acme/docs/t/"+ent1ID.ID+"/") {
		t.Fatalf("changing keyPrefix must not break existing file URL, got %q", afterURL.URL)
	}
	fileV2 := uploadFile(ent1, "v2.txt", []byte("v2 payload"))
	if !strings.HasPrefix(fileV2.ObjectKey, "acme/v2/t/"+ent1ID.ID+"/") {
		t.Fatalf("expected new upload under acme/v2, got %+v", fileV2)
	}

	// 有文件引用时不可删除该 S3 存储
	ent1.fail("DELETE", "/storages/"+ent1S3ID.ID, nil, 400, 40001)

	// 8. 普通租户允许取消 isDefault -> 新上传回退平台存储，但保留旧 S3 用于历史文件下载
	ent1.ok("PUT", "/storages/"+ent1S3ID.ID, map[string]any{
		"name": "Ent1 OSS", "driver": "s3", "isDefault": false,
		"endpoint": mockS3.URL, "region": "us-east-1", "bucket": "ent1-bucket",
		"keyPrefix": "acme/v2", "accessKeyId": "ak-ent1", "secretAccessKey": "",
		"forcePathStyle": true, "status": 1,
	}, nil)
	ent1.ok("GET", "/storages", nil, &stList)
	if len(stList) != 2 || !stList[0].Inherited || stList[1].Inherited {
		t.Fatalf("expected platform fallback + non-default tenant storage, got %+v", stList)
	}
	fileReverted := uploadFile(ent1, "reverted.txt", []byte("back on platform"))
	if fileReverted.StorageID != "1" || fileReverted.Driver != "local" {
		t.Fatalf("expected upload after clearing isDefault to revert to platform storage 1, got %+v", fileReverted)
	}

	// 9. ent2 严格跨租户隔离：不可查看/改/删 ent1 存储，且上传不命中 ent1 S3
	ent2.fail("PUT", "/storages/"+ent1S3ID.ID, map[string]any{
		"name": "Hijack", "driver": "s3", "endpoint": mockS3.URL, "bucket": "b",
		"accessKeyId": "a", "secretAccessKey": "s", "status": 1,
	}, 404, 40400)
	ent2.fail("DELETE", "/storages/"+ent1S3ID.ID, nil, 404, 40400)
	mu.Lock()
	putsBeforeEnt2 := len(s3Puts)
	mu.Unlock()
	ent2File := uploadFile(ent2, "ent2.txt", []byte("ent2 payload"))
	if ent2File.StorageID != "1" {
		t.Fatalf("ent2 must use platform storage 1, got %+v", ent2File)
	}
	mu.Lock()
	if len(s3Puts) != putsBeforeEnt2 {
		mu.Unlock()
		t.Fatalf("ent2 upload must not hit ent1 mock S3")
	}
	mu.Unlock()

	// 10. 清理引用文件后，普通租户可直接删除自有默认存储回退平台
	ent1.ok("DELETE", "/files/"+fileAfter.ID, nil, nil)
	ent1.ok("DELETE", "/files/"+fileV2.ID, nil, nil)
	ent1.ok("PUT", "/storages/"+ent1S3ID.ID, map[string]any{
		"name": "Ent1 OSS", "driver": "s3", "isDefault": true,
		"endpoint": mockS3.URL, "region": "us-east-1", "bucket": "ent1-bucket",
		"keyPrefix": "acme/v2", "accessKeyId": "ak-ent1", "secretAccessKey": "",
		"forcePathStyle": true, "status": 1,
	}, nil)
	ent1.ok("DELETE", "/storages/"+ent1S3ID.ID, nil, nil)
}
