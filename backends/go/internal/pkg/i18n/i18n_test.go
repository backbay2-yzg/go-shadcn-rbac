package i18n

import "testing"

func TestNormalizeAcceptLanguage(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"", LocaleZhCN},
		{"zh-CN,zh;q=0.9,en;q=0.8", LocaleZhCN},
		{"en-US,en;q=0.9,zh-CN;q=0.8", LocaleEnUS},
		{"en-GB", LocaleEnUS},
		{"en;q=0.5,zh-Hans;q=0.9", LocaleZhCN},
		{"fr-FR,en;q=0.7", LocaleEnUS},
		{"ja-JP,fr;q=0.8", LocaleZhCN},
		{"en;q=0,zh-CN;q=0.5", LocaleZhCN},
	}
	for _, tc := range cases {
		if got := Normalize(tc.header); got != tc.want {
			t.Errorf("Normalize(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestTranslateMessage(t *testing.T) {
	cases := []struct {
		locale string
		in     string
		want   string
	}{
		{LocaleZhCN, "租户、账号或密码错误", "租户、账号或密码错误"},
		{LocaleEnUS, "租户、账号或密码错误", "Invalid tenant, username, or password"},
		{LocaleEnUS, "需要多因素认证（MFA）", "Multi-factor authentication (MFA) is required"},
		{LocaleEnUS, "密码字节长度不能超过 72 字节", "Password must not exceed 72 bytes"},
		{LocaleEnUS, "角色不存在", "Role not found"},
		{LocaleEnUS, "用户名 alice 已存在", "Username alice already exists"},
		{LocaleEnUS, "登录失败次数过多，请 15 分钟后再试", "Too many failed login attempts, please try again in 15 minutes"},
		{LocaleEnUS, "角色已分配给 3 个用户，不能删除", "Role is assigned to 3 user(s) and cannot be deleted"},
		{LocaleEnUS, "套餐正在被 2 个租户使用，不能删除", "Package is used by 2 tenant(s) and cannot be deleted"},
		{LocaleEnUS, "包含不可分配的权限：1300", "Contains unassignable permission: 1300"},
		{LocaleEnUS, "无权分配角色：管理员", "Not authorized to assign role: 管理员"},
		{LocaleEnUS, "当前角色要求开启多因素认证（MFA），请先前往个人中心完成绑定", "Your role requires multi-factor authentication (MFA); please enable it in your profile first"},
		{LocaleEnUS, "内置管理员角色的数据权限固定为全部", "Built-in administrator role data scope is fixed to all"},
		{LocaleEnUS, "账号(2-64位)、昵称(1-64位)和初始密码(6-64位)格式不正确", "Invalid username (2-64 chars), nickname (1-64 chars), or initial password (6-64 chars)"},
		{LocaleEnUS, "新密码不能与最近 3 次使用过的密码重复", "New password cannot reuse any of your last 3 passwords"},
		{LocaleEnUS, "新密码不能与最近 3 次使用过的密码相同", "New password cannot reuse any of your last 3 passwords"},
		{LocaleEnUS, "账号不存在", "Account not found"},
		{LocaleEnUS, "接口文档不存在", "API documentation not found"},
		{LocaleEnUS, "消息不存在", "Message not found"},
		{LocaleEnUS, "通知渠道不存在", "Notification channel not found"},
		{LocaleEnUS, "消息模板不存在", "Notification template not found"},
		{LocaleEnUS, "三方登录提供商不存在", "OAuth provider not found"},
		{LocaleEnUS, "绑定账号不存在", "Linked account not found"},
		{LocaleEnUS, "当前租户账号数已达上限（50）", "Tenant user limit (50) has been reached"},
		{LocaleEnUS, "密码验证失败次数过多，请 10 分钟后再试", "Too many failed password verification attempts, please try again in 10 minutes"},
		{LocaleEnUS, "渠道编码 default 已存在", "Channel code default already exists"},
		{LocaleEnUS, "模板 verify_code (zh-CN) 已存在", "Template verify_code (zh-CN) already exists"},
		{LocaleEnUS, "存储配置下仍有 4 个文件引用，不能删除", "Storage configuration is still referenced by 4 file(s) and cannot be deleted"},
		{LocaleEnUS, "字典编码 status 已被当前租户覆盖", "Dictionary code status is already overridden by the current tenant"},
		{LocaleEnUS, "字典编码 status 与平台字典冲突", "Dictionary code status conflicts with a platform dictionary"},
		{LocaleEnUS, "twilio 驱动仅支持 sms 渠道类型", "Driver twilio only supports the sms channel type"},
		{LocaleEnUS, "无权操作内置角色：租户管理员", "Not authorized to manage built-in role: 租户管理员"},
		{LocaleEnUS, "发送失败：connection refused", "Send failed: connection refused"},
		{LocaleEnUS, "创建用户失败，请检查数据格式", "Failed to create user; please check the data format"},
		{LocaleEnUS, "任务正在执行中，请稍后再试", "Job is currently running; please try again later"},
		{LocaleEnUS, "无权修改已分配给数据范围之外用户的角色", "Not authorized to modify a role assigned to users outside your data scope"},
		{LocaleEnUS, "不能停用或取消自身持有的强制 MFA 角色", "You cannot disable or remove required MFA from a role assigned to yourself"},
		{LocaleEnUS, "长度不能超过 1000", "must be at most 1000 characters"},
		{LocaleEnUS, "Custom English message", "Custom English message"},
	}
	for _, tc := range cases {
		if got := TranslateMessage(tc.locale, tc.in); got != tc.want {
			t.Errorf("TranslateMessage(%q, %q) = %q, want %q", tc.locale, tc.in, got, tc.want)
		}
	}
}
