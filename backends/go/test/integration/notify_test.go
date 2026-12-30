package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"rbac/server/internal/config"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
)

func TestNotifyModule(t *testing.T) {
	freshDB(t)

	// 1. 默认关闭返回 40400
	srvOff := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
	})
	cOff := newClient(t, srvOff)
	cOff.login("", "admin", "admin123")
	cOff.fail("GET", "/notify/channels", nil, 404, 40400)

	// 2. 开启 notify
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["notify"] = true
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 默认存在 console 邮件与短信渠道
	var channels []struct {
		ID        string `json:"id"`
		Code      string `json:"code"`
		Driver    string `json:"driver"`
		HasSecret bool   `json:"hasSecret"`
	}
	admin.ok("GET", "/notify/channels", nil, &channels)
	if len(channels) < 2 {
		t.Fatalf("expected seeded default channels, got %d", len(channels))
	}

	// 校验安全规则：渠道与驱动不匹配、默认渠道停用、内网 SSRF 地址均被拦截
	admin.fail("POST", "/notify/channels", map[string]any{
		"code": "bad_pair", "name": "Bad Pair", "channelType": "sms", "driver": "smtp",
		"host": "smtp.example.com", "port": 587, "from": "a@example.com", "status": 1,
	}, 400, 40000)
	admin.fail("POST", "/notify/channels", map[string]any{
		"code": "disabled_def", "name": "Disabled Def", "channelType": "email", "driver": "console",
		"isDefault": true, "status": 2,
	}, 400, 40001)
	admin.fail("POST", "/notify/channels", map[string]any{
		"code": "ssrf_sms", "name": "SSRF SMS", "channelType": "sms", "driver": "aliyun",
		"endpoint": "http://169.254.169.254/latest/meta-data/", "status": 1,
	}, 400, 40000)

	// 新增一个带密钥的 SMTP 渠道（非默认），验证数据库密文存储且接口脱敏
	var chID idResult
	admin.ok("POST", "/notify/channels", map[string]any{
		"code":        "smtp_backup",
		"name":        "Backup SMTP",
		"channelType": "email",
		"driver":      "smtp",
		"host":        "smtp.example.com",
		"port":        587,
		"username":    "noreply@example.com",
		"password":    "super-secret-smtp-pwd",
		"from":        "noreply@example.com",
		"isDefault":   false,
		"status":      1,
	}, &chID)

	var rawCh model.NotifyChannel
	if err := db.From(ctxkit.WithTenant(context.Background(), 1)).First(&rawCh, chID.ID).Error; err != nil {
		t.Fatal(err)
	}
	if rawCh.ConfigJSON == nil || !strings.HasPrefix(*rawCh.ConfigJSON, "enc:v1:") || strings.Contains(*rawCh.ConfigJSON, "super-secret-smtp-pwd") {
		t.Fatalf("expected encrypted config_json, got %v", rawCh.ConfigJSON)
	}
	admin.ok("DELETE", "/notify/channels/"+chID.ID, nil, nil)

	// 拒绝含 CRLF 注入的收件人地址
	admin.fail("POST", "/notify/send", map[string]any{
		"templateCode": "auth_verify_email",
		"locale":       "en-US",
		"recipient":    "alice@example.com\r\nBcc: evil@example.com",
		"vars":         map[string]string{"code": "482910", "minutes": "5"},
	}, 400, 40000)

	// 按双语验证码模板发送：非敏感占位符正常渲染，明文验证码在返回与日志中均必须脱敏为 ******
	var logEn struct {
		Subject string `json:"subject"`
		Content string `json:"content"`
		Status  int    `json:"status"`
	}
	admin.ok("POST", "/notify/send", map[string]any{
		"templateCode": "auth_verify_email",
		"locale":       "en-US",
		"recipient":    "alice@example.com",
		"vars":         map[string]string{"code": "482910", "minutes": "5"},
	}, &logEn)
	if logEn.Status != 1 || strings.Contains(logEn.Content, "482910") || !strings.Contains(logEn.Content, "******") || !strings.Contains(logEn.Subject, "Verification") {
		t.Fatalf("expected redacted OTP in en-US send result: %+v", logEn)
	}

	var logZh struct {
		Subject string `json:"subject"`
		Content string `json:"content"`
		Status  int    `json:"status"`
	}
	admin.ok("POST", "/notify/send", map[string]any{
		"templateCode": "auth_verify_sms",
		"locale":       "zh-CN",
		"recipient":    "+14155550101",
		"vars":         map[string]string{"code": "654321", "minutes": "5"},
	}, &logZh)
	if logZh.Status != 1 || strings.Contains(logZh.Content, "654321") || !strings.Contains(logZh.Content, "******") {
		t.Fatalf("expected redacted OTP in zh-CN send result: %+v", logZh)
	}

	// 非验证码模板正常保留明文变量渲染
	var tplID idResult
	admin.ok("POST", "/notify/templates", map[string]any{
		"code": "welcome_notice", "locale": "en-US", "channelType": "email",
		"name": "Welcome", "subject": "Hello {{name}}", "content": "Welcome {{name}} to RBAC", "status": 1,
	}, &tplID)
	var logWelcome struct {
		Content string `json:"content"`
		Status  int    `json:"status"`
	}
	admin.ok("POST", "/notify/send", map[string]any{
		"templateCode": "welcome_notice", "locale": "en-US",
		"recipient": "bob@example.com", "vars": map[string]string{"name": "Bob"},
	}, &logWelcome)
	if logWelcome.Status != 1 || !strings.Contains(logWelcome.Content, "Welcome Bob") {
		t.Fatalf("unexpected welcome send result: %+v", logWelcome)
	}

	var logsPage struct {
		Items []struct {
			Recipient string `json:"recipient"`
			Content   string `json:"content"`
		} `json:"items"`
		Total int `json:"total"`
	}
	admin.ok("GET", "/notify/logs", nil, &logsPage)
	if logsPage.Total < 3 {
		t.Fatalf("expected >= 3 notify logs, got %d", logsPage.Total)
	}
	for _, it := range logsPage.Items {
		if strings.Contains(it.Content, "482910") || strings.Contains(it.Content, "654321") {
			t.Fatalf("plaintext OTP leaked into /notify/logs: %+v", it)
		}
	}
}

func TestNotifyMultiTenantScopingAndCloudSMS(t *testing.T) {
	freshDB(t)

	type smsCall struct {
		Sig  string
		Body map[string]any
	}
	var (
		mu         sync.Mutex
		alphaCalls []smsCall
	)
	alphaSMS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		alphaCalls = append(alphaCalls, smsCall{Sig: r.Header.Get("X-Notify-Signature"), Body: body})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer alphaSMS.Close()

	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = true
		cfg.Features["notify"] = true
		cfg.Security.AllowPrivateOutbound = true
	})

	plat := newClient(t, srv)
	plat.login("", "admin", "admin123")

	// 平台配置一个带敏感信息的默认阿里云短信渠道（验证普通租户视图不会泄露平台端点或密钥）
	var platSMSChID idResult
	plat.ok("POST", "/notify/channels", map[string]any{
		"code":        "plat_aliyun_sms",
		"name":        "Platform Aliyun SMS",
		"channelType": "sms",
		"driver":      "aliyun",
		"endpoint":    "https://sms-gateway.platform.example.com/send",
		"signName":    "PlatformBrand",
		"authToken":   "platform-secret-hmac-key",
		"isDefault":   true,
		"status":      1,
	}, &platSMSChID)

	// 创建两个使用标准套餐（packageId=1）的租户：000025 自动授予 5300..5403
	var alphaID, betaID idResult
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "alpha", "name": "Alpha", "packageId": "1", "status": 1,
		"adminUsername": "aadmin", "adminPassword": "Password1",
	}, &alphaID)
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "beta", "name": "Beta", "packageId": "1", "status": 1,
		"adminUsername": "badmin", "adminPassword": "Password1",
	}, &betaID)

	// 再创建一个不含通知渠道权限（5400..5403）的轻量套餐，验证套餐仍可精细控制渠道菜单开放范围
	var litePkg idResult
	plat.ok("POST", "/tenant/packages", map[string]any{
		"name": "TplOnlyPkg", "status": 1,
		"permissionIds": []string{"5000", "5300", "5301", "5302", "5303", "5500", "5501"},
	}, &litePkg)
	plat.ok("POST", "/tenant/tenants", map[string]any{
		"code": "gamma", "name": "Gamma", "packageId": litePkg.ID, "status": 1,
		"adminUsername": "gadmin", "adminPassword": "Password1",
	}, nil)

	alpha := newClient(t, srv)
	alpha.login("alpha", "aadmin", "Password1")
	beta := newClient(t, srv)
	beta.login("beta", "badmin", "Password1")
	gamma := newClient(t, srv)
	gamma.login("gamma", "gadmin", "Password1")

	// Gamma 有模板权限但无渠道权限
	gamma.ok("GET", "/notify/templates", nil, nil)
	gamma.fail("GET", "/notify/channels", nil, 403, 40300)

	// 1. Alpha 初始渠道列表应看到脱敏后的平台兜底渠道（绝不泄露平台 endpoint/signName/hasSecret）
	type chItem struct {
		ID          string `json:"id"`
		Code        string `json:"code"`
		ChannelType string `json:"channelType"`
		Driver      string `json:"driver"`
		Endpoint    string `json:"endpoint"`
		SignName    string `json:"signName"`
		HasSecret   bool   `json:"hasSecret"`
		Inherited   bool   `json:"inherited"`
	}
	var alphaChs []chItem
	alpha.ok("GET", "/notify/channels", nil, &alphaChs)
	if len(alphaChs) != 2 {
		t.Fatalf("expected 2 inherited fallback channels (email+sms), got %+v", alphaChs)
	}
	for _, ch := range alphaChs {
		if !ch.Inherited || ch.Endpoint != "" || ch.SignName != "" || ch.HasSecret {
			t.Fatalf("inherited platform channel leaked details or wrong flag: %+v", ch)
		}
	}

	// 普通租户不能修改或删除平台渠道（40400）
	alpha.fail("PUT", "/notify/channels/"+platSMSChID.ID, map[string]any{
		"code": "hack", "name": "Hack", "channelType": "sms", "driver": "console", "status": 1,
	}, 404, 40400)
	alpha.fail("DELETE", "/notify/channels/"+platSMSChID.ID, nil, 404, 40400)

	// 2. Alpha 初始模板列表应看到 4 条继承自平台的内置模板，且不能直接改/删平台模板
	type tplItem struct {
		ID                 string `json:"id"`
		Code               string `json:"code"`
		Locale             string `json:"locale"`
		ChannelType        string `json:"channelType"`
		SignName           string `json:"signName"`
		ProviderTemplateID string `json:"providerTemplateId"`
		Inherited          bool   `json:"inherited"`
		Overridden         bool   `json:"overridden"`
	}
	type tplPage struct {
		Items []tplItem `json:"items"`
		Total int       `json:"total"`
	}
	var alphaTpls tplPage
	alpha.ok("GET", "/notify/templates", nil, &alphaTpls)
	if alphaTpls.Total != 4 {
		t.Fatalf("expected 4 inherited platform templates, got %d", alphaTpls.Total)
	}
	var platSmsTplID string
	for _, it := range alphaTpls.Items {
		if !it.Inherited || it.Overridden {
			t.Fatalf("expected inherited=true overridden=false, got %+v", it)
		}
		if it.Code == "auth_verify_sms" && it.Locale == "zh-CN" {
			platSmsTplID = it.ID
		}
	}
	alpha.fail("DELETE", "/notify/templates/"+platSmsTplID, nil, 404, 40400)

	// 3. Alpha 配置自己的阿里云短信渠道 + 覆盖 auth_verify_sms (zh-CN) + 新建租户专属业务模板 order_paid_sms
	var alphaChID idResult
	alpha.ok("POST", "/notify/channels", map[string]any{
		"code":        "alpha_sms",
		"name":        "Alpha Aliyun SMS",
		"channelType": "sms",
		"driver":      "aliyun",
		"endpoint":    alphaSMS.URL,
		"signName":    "AlphaChanSign",
		"authToken":   "alpha-secret-token",
		"isDefault":   true,
		"status":      1,
	}, &alphaChID)

	// 此时 Alpha 渠道列表中 sms 已切换为自有渠道，email 仍为平台兜底
	alpha.ok("GET", "/notify/channels", nil, &alphaChs)
	if len(alphaChs) != 2 {
		t.Fatalf("expected 1 inherited email + 1 tenant sms channel, got %+v", alphaChs)
	}
	for _, ch := range alphaChs {
		if ch.ChannelType == "sms" && (ch.Inherited || ch.Code != "alpha_sms" || !ch.HasSecret) {
			t.Fatalf("expected Alpha's own sms channel, got %+v", ch)
		}
		if ch.ChannelType == "email" && !ch.Inherited {
			t.Fatalf("expected platform fallback email channel, got %+v", ch)
		}
	}

	var alphaOtpTplID, alphaOrderTplID idResult
	alpha.ok("POST", "/notify/templates", map[string]any{
		"code":               "auth_verify_sms",
		"locale":             "zh-CN",
		"channelType":        "sms",
		"name":               "Alpha 短信验证码",
		"content":            "【AlphaTech】您的验证码为 {{code}}，{{minutes}} 分钟内有效。",
		"signName":           "AlphaTech",
		"providerTemplateId": "SMS_ALPHA_OTP_01",
		"status":             1,
	}, &alphaOtpTplID)
	alpha.ok("POST", "/notify/templates", map[string]any{
		"code":               "order_paid_sms",
		"locale":             "zh-CN",
		"channelType":        "sms",
		"name":               "Alpha 订单支付通知",
		"content":            "订单 {{orderNo}} 已支付成功。",
		"signName":           "",
		"providerTemplateId": "SMS_ALPHA_ORD_02",
		"status":             1,
	}, &alphaOrderTplID)

	// 验证 Alpha 列表合并状态：共 5 条（1 已覆盖 + 3 平台默认 + 1 租户自建）
	alpha.ok("GET", "/notify/templates", nil, &alphaTpls)
	if alphaTpls.Total != 5 {
		t.Fatalf("expected 5 merged templates for Alpha, got %d", alphaTpls.Total)
	}
	byKey := map[string]tplItem{}
	for _, it := range alphaTpls.Items {
		byKey[it.Code+"|"+it.Locale] = it
	}
	if got := byKey["auth_verify_sms|zh-CN"]; got.Inherited || !got.Overridden || got.SignName != "AlphaTech" || got.ProviderTemplateID != "SMS_ALPHA_OTP_01" {
		t.Fatalf("unexpected overridden auth_verify_sms row: %+v", got)
	}
	if got := byKey["auth_verify_sms|en-US"]; !got.Inherited || got.Overridden {
		t.Fatalf("expected en-US still inherited, got %+v", got)
	}
	if got := byKey["order_paid_sms|zh-CN"]; got.Inherited || got.Overridden || got.ProviderTemplateID != "SMS_ALPHA_ORD_02" {
		t.Fatalf("unexpected custom order_paid_sms row: %+v", got)
	}

	// 4. Alpha 发送覆盖后的验证码短信 -> 命中 Alpha 渠道、模板级签名覆盖渠道签名、透传 templateId & 真实 templateParams、日志脱敏 OTP
	var sendOtpRes struct {
		Driver  string `json:"driver"`
		Content string `json:"content"`
		Status  int    `json:"status"`
	}
	alpha.ok("POST", "/notify/send", map[string]any{
		"templateCode": "auth_verify_sms",
		"locale":       "zh-CN",
		"recipient":    "+8613800138000",
		"vars":         map[string]string{"code": "987654", "minutes": "5"},
	}, &sendOtpRes)
	if sendOtpRes.Status != 1 || sendOtpRes.Driver != "aliyun" || !strings.Contains(sendOtpRes.Content, "AlphaTech") || strings.Contains(sendOtpRes.Content, "987654") {
		t.Fatalf("unexpected Alpha OTP send result: %+v", sendOtpRes)
	}

	// Alpha 发送业务模板（模板 signName 为空 -> 自动沿用渠道 signName: AlphaChanSign）
	alpha.ok("POST", "/notify/send", map[string]any{
		"templateCode": "order_paid_sms",
		"locale":       "zh-CN",
		"recipient":    "+8613800138000",
		"vars":         map[string]string{"orderNo": "ORD-2026-99"},
	}, nil)

	mu.Lock()
	if len(alphaCalls) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 webhook calls to Alpha SMS gateway, got %d", len(alphaCalls))
	}
	call1, call2 := alphaCalls[0], alphaCalls[1]
	mu.Unlock()

	if len(call1.Sig) != 64 || call1.Body["signName"] != "AlphaTech" || call1.Body["templateId"] != "SMS_ALPHA_OTP_01" {
		t.Fatalf("unexpected call1 payload: %+v", call1)
	}
	if p1, ok := call1.Body["templateParams"].(map[string]any); !ok || p1["code"] != "987654" {
		t.Fatalf("expected raw OTP in gateway templateParams, got %+v", call1.Body["templateParams"])
	}
	if call2.Body["signName"] != "AlphaChanSign" || call2.Body["templateId"] != "SMS_ALPHA_ORD_02" {
		t.Fatalf("expected channel signName fallback on call2, got %+v", call2)
	}

	// 5. Beta 跨租户严格隔离：看不到 Alpha 模板、不能改删 Alpha 模板与渠道
	var betaTpls tplPage
	beta.ok("GET", "/notify/templates", nil, &betaTpls)
	if betaTpls.Total != 4 {
		t.Fatalf("Beta should only see 4 platform default templates, got %d", betaTpls.Total)
	}
	beta.fail("PUT", "/notify/templates/"+alphaOtpTplID.ID, map[string]any{
		"code": "auth_verify_sms", "locale": "zh-CN", "channelType": "sms",
		"name": "Hijack", "content": "hijack", "status": 1,
	}, 404, 40400)
	beta.fail("DELETE", "/notify/templates/"+alphaOrderTplID.ID, nil, 404, 40400)
	beta.fail("DELETE", "/notify/channels/"+alphaChID.ID, nil, 404, 40400)

	// Beta 配置自己的 console 短信渠道，同编码模板互不冲突，且发送绝不命中 Alpha 网关
	beta.ok("POST", "/notify/channels", map[string]any{
		"code": "beta_sms", "name": "Beta Console SMS", "channelType": "sms",
		"driver": "console", "isDefault": true, "status": 1,
	}, nil)
	beta.ok("POST", "/notify/templates", map[string]any{
		"code": "auth_verify_sms", "locale": "zh-CN", "channelType": "sms",
		"name": "Beta 短信验证码", "content": "【BetaCorp】验证码 {{code}}",
		"signName": "BetaCorp", "providerTemplateId": "SMS_BETA_01", "status": 1,
	}, nil)
	var betaSend struct {
		Driver  string `json:"driver"`
		Content string `json:"content"`
	}
	beta.ok("POST", "/notify/send", map[string]any{
		"templateCode": "auth_verify_sms", "locale": "zh-CN",
		"recipient": "+8613900139000", "vars": map[string]string{"code": "555666"},
	}, &betaSend)
	if betaSend.Driver != "console" || !strings.Contains(betaSend.Content, "BetaCorp") {
		t.Fatalf("unexpected Beta send result: %+v", betaSend)
	}
	mu.Lock()
	if len(alphaCalls) != 2 {
		mu.Unlock()
		t.Fatalf("Beta send must not hit Alpha SMS gateway, got %d calls", len(alphaCalls))
	}
	mu.Unlock()

	// 6. 删除 Alpha 覆盖模板与默认渠道后，自动恢复继承平台默认
	alpha.ok("DELETE", "/notify/templates/"+alphaOtpTplID.ID, nil, nil)
	alpha.ok("GET", "/notify/templates", nil, &alphaTpls)
	for _, it := range alphaTpls.Items {
		if it.Code == "auth_verify_sms" && it.Locale == "zh-CN" && (!it.Inherited || it.Overridden) {
			t.Fatalf("expected auth_verify_sms reverted to platform default, got %+v", it)
		}
	}
	alpha.ok("DELETE", "/notify/channels/"+alphaChID.ID, nil, nil)
	alpha.ok("GET", "/notify/channels", nil, &alphaChs)
	for _, ch := range alphaChs {
		if ch.ChannelType == "sms" && !ch.Inherited {
			t.Fatalf("expected sms channel reverted to platform fallback, got %+v", ch)
		}
	}
}
