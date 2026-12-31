package i18n

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	LocaleZhCN    = "zh-CN"
	LocaleEnUS    = "en-US"
	DefaultLocale = LocaleZhCN
)

// SupportedLocales 返回系统支持的语言列表（新切片副本）。
func SupportedLocales() []string {
	return []string{LocaleZhCN, LocaleEnUS}
}

// IsSupported 判断是否为系统支持的精确语言代码。
func IsSupported(locale string) bool {
	return locale == LocaleZhCN || locale == LocaleEnUS
}

type langRange struct {
	tag string
	q   float64
	idx int
}

// Normalize 解析 HTTP Accept-Language 或语言标签，返回受支持的语言代码（默认 zh-CN）。
func Normalize(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return DefaultLocale
	}
	parts := strings.Split(header, ",")
	ranges := make([]langRange, 0, len(parts))
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segs := strings.Split(part, ";")
		tag := strings.ToLower(strings.TrimSpace(segs[0]))
		if tag == "" {
			continue
		}
		q := 1.0
		for _, param := range segs[1:] {
			param = strings.TrimSpace(param)
			if strings.HasPrefix(strings.ToLower(param), "q=") {
				if v, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64); err == nil {
					q = v
				}
			}
		}
		if q <= 0 {
			continue
		}
		ranges = append(ranges, langRange{tag: tag, q: q, idx: i})
	}
	sort.SliceStable(ranges, func(i, j int) bool {
		if ranges[i].q != ranges[j].q {
			return ranges[i].q > ranges[j].q
		}
		return ranges[i].idx < ranges[j].idx
	})
	for _, r := range ranges {
		switch {
		case r.tag == "en" || strings.HasPrefix(r.tag, "en-") || strings.HasPrefix(r.tag, "en_"):
			return LocaleEnUS
		case r.tag == "zh" || strings.HasPrefix(r.tag, "zh-") || strings.HasPrefix(r.tag, "zh_"):
			return LocaleZhCN
		}
	}
	return DefaultLocale
}

// TranslateValidation 将 validator 校验标签翻译为指定语言的字段提示。
func TranslateValidation(locale, tag, param string, isString bool) string {
	if Normalize(locale) == LocaleEnUS {
		switch tag {
		case "required":
			return "is required"
		case "min":
			if isString {
				return fmt.Sprintf("must be at least %s characters", param)
			}
			return fmt.Sprintf("must be at least %s", param)
		case "max":
			if isString {
				return fmt.Sprintf("must be at most %s characters", param)
			}
			return fmt.Sprintf("must be at most %s", param)
		case "oneof":
			return fmt.Sprintf("must be one of [%s]", param)
		case "email":
			return "must be a valid email address"
		case "gte":
			return fmt.Sprintf("must be greater than or equal to %s", param)
		case "lte":
			return fmt.Sprintf("must be less than or equal to %s", param)
		case "code":
			return "must start with a letter and contain only letters, digits, or underscores"
		case "lowercode":
			return "must start with a lowercase letter and contain only lowercase letters, digits, or underscores"
		case "slug":
			return "must start with a lowercase letter and contain only lowercase letters, digits, or hyphens"
		case "phone":
			return "must be a valid phone number"
		case "locale":
			return "unsupported locale"
		default:
			return "invalid format"
		}
	}

	switch tag {
	case "required":
		return "不能为空"
	case "min":
		if isString {
			return fmt.Sprintf("长度不能少于 %s", param)
		}
		return fmt.Sprintf("不能小于 %s", param)
	case "max":
		if isString {
			return fmt.Sprintf("长度不能超过 %s", param)
		}
		return fmt.Sprintf("不能大于 %s", param)
	case "oneof":
		return fmt.Sprintf("必须是 [%s] 之一", param)
	case "email":
		return "邮箱格式不正确"
	case "gte":
		return fmt.Sprintf("不能小于 %s", param)
	case "lte":
		return fmt.Sprintf("不能大于 %s", param)
	case "code":
		return "只能以字母开头，包含字母、数字、下划线"
	case "lowercode":
		return "只能以小写字母开头，包含小写字母、数字、下划线"
	case "slug":
		return "只能以小写字母开头，包含小写字母、数字、中划线"
	case "phone":
		return "电话号码格式不正确"
	case "locale":
		return "不支持的语言选项"
	default:
		return "格式不正确"
	}
}

var exactEnMessages = map[string]string{
	// 预定义错误码消息
	"参数校验失败":                       "Validation failed",
	"操作失败":                         "Operation failed",
	"未登录或令牌无效":                     "Unauthorized or invalid token",
	"访问令牌已过期":                      "Access token has expired",
	"登录状态已失效，请重新登录":                "Session has expired, please sign in again",
	"租户、账号或密码错误":                   "Invalid tenant, username, or password",
	"验证码错误或已过期":                    "Invalid or expired captcha",
	"需要多因素认证（MFA）":                 "Multi-factor authentication (MFA) is required",
	"无权限访问":                        "Access denied",
	"租户已停用或已过期":                    "Tenant is disabled or expired",
	"账号已停用":                        "Account is disabled",
	"需先修改密码后方可继续操作":                "Password change required before continuing",
	"当前角色要求开启多因素认证（MFA），请先前往个人中心完成绑定": "Your role requires multi-factor authentication (MFA); please enable it in your profile first",
	"演示模式已开启，禁止修改或删除数据":            "Demo mode is enabled; modifying or deleting data is disabled",
	"密码必须同时包含大写字母、小写字母和数字":         "Password must include uppercase, lowercase letters, and digits",
	"密码字节长度不能超过 72 字节":             "Password must not exceed 72 bytes",
	"资源不存在":                        "Resource not found",
	"数据已存在":                        "Data already exists",
	"请求过于频繁，请稍后再试":                 "Too many requests, please try again later",
	"服务器内部错误":                      "Internal server error",
	"接口不存在":                        "Endpoint not found",

	// 绑定与格式错误
	"不能为空":    "is required",
	"ID 格式不正确": "Invalid ID format",
	"类型错误":    "Invalid type",
	"请求体不能为空": "Request body cannot be empty",
	"请求格式错误":  "Invalid request format",

	// 认证、MFA、自助服务与三方登录
	"原密码不正确":                           "Current password is incorrect",
	"MFA 验证会话已过期，请重新登录":                "MFA verification session has expired, please sign in again",
	"MFA 验证失败次数过多，请重新登录":               "Too many failed MFA attempts, please sign in again",
	"MFA 验证失败次数过多，请稍后再试":               "Too many failed MFA attempts, please try again later",
	"动态验证码或恢复码无效":                      "Invalid authenticator code or recovery code",
	"MFA 初始化已过期，请重新生成密钥":               "MFA setup session has expired, please generate a new secret",
	"6 位动态验证码不正确":                      "Invalid 6-digit authenticator code",
	"当前角色已强制要求开启 MFA，无法自行关闭":           "Your role requires MFA and it cannot be disabled",
	"当前账号未启用 MFA":                      "MFA is not enabled on this account",
	"当前账号已启用 MFA，请先关闭后再重新绑定":           "MFA is already enabled; please disable it before setting up again",
	"不能重置自己的 MFA":                      "You cannot reset your own MFA",
	"模拟会话不允许操作 MFA 设置":                 "MFA settings cannot be modified during an impersonated session",
	"验证码错误次数过多，请重新获取":                  "Too many invalid verification code attempts, please request a new code",
	"当前未开放用户自助注册":                      "Self-service registration is currently disabled",
	"验证码发送过于频繁，请 60 秒后再试":              "Verification code sent too frequently, please try again in 60 seconds",
	"用户名长度不能少于 2 位":                    "Username must be at least 2 characters",
	"请填写邮箱或手机号用于接收验证码":                 "Please provide an email address or phone number for verification",
	"请仅填写邮箱或手机号其中一项":                   "Please provide either an email address or a phone number, not both",
	"当前渠道不支持该联系方式":                     "Contact type does not match the selected channel",
	"邮箱格式不正确":                          "Invalid email address format",
	"联系电话格式不正确":                        "Invalid phone number format",
	"头像链接格式不正确，仅支持 http/https 地址":      "Invalid avatar URL; only http/https URLs are supported",
	"redirectUri 与已配置的回调地址不匹配":         "redirectUri does not match the configured callback URL",
	"redirectUri 格式不合法":                "Invalid redirectUri format",
	"redirectUri 来源不在允许范围内":            "redirectUri origin is not allowed",
	"授权状态无效或已过期，请重新发起登录":               "Authorization state is invalid or expired, please sign in again",
	"授权状态不匹配":                          "Authorization state mismatch",
	"授权状态仅用于账号绑定，请重新发起登录":              "Authorization state is only for account binding, please sign in again",
	"授权状态仅用于三方登录，请从个人中心重新发起绑定":         "Authorization state is only for sign-in, please initiate binding from your profile",
	"该三方账号未绑定系统用户，请先登录后在个人中心绑定":        "This third-party account is not linked to a user; please sign in and link it in your profile",
	"授权状态所属租户不匹配":                      "Authorization state tenant mismatch",
	"授权状态与当前登录用户不匹配":                   "Authorization state does not match the current user",
	"该三方账号已被其他用户绑定":                    "This third-party account is already linked to another user",

	// 部门、字典、菜单、岗位
	"上级不能是自己":                            "Parent cannot be itself",
	"不能移动到自己的下级":                         "Cannot move under its own descendant",
	"存在下级部门，不能删除":                        "Department has child departments and cannot be deleted",
	"部门下存在用户，不能删除":                       "Department still has users and cannot be deleted",
	"上级部门不存在":                            "Parent department not found",
	"部门不存在":                              "Department not found",
	"部门已停用，不能分配用户":                       "Department is disabled and cannot be assigned to users",
	"字典类型不存在":                            "Dictionary type not found",
	"该系统字典不允许租户覆盖":                       "This system dictionary does not allow tenant overrides",
	"该字典为平台可覆盖字典，请使用「自定义覆盖」克隆":           "This is an overridable platform dictionary; please use Override to customize it",
	"平台租户请直接修改字典":                        "Platform tenant should edit dictionaries directly",
	"该字典不允许租户覆盖":                         "This dictionary does not allow tenant overrides",
	"内置字典不能修改编码":                         "Built-in dictionary code cannot be modified",
	"内置系统字典不允许开放租户覆盖":                    "Built-in system dictionaries cannot allow tenant overrides",
	"已覆盖的平台字典不能修改编码":                     "Overridden platform dictionary code cannot be modified",
	"内置字典不能删除":                           "Built-in dictionary cannot be deleted",
	"字典类型不存在或未由当前租户接管":                   "Dictionary type not found or not owned by current tenant",
	"存在子菜单，不能删除":                         "Menu has child items and cannot be deleted",
	"存在子节点，不能修改为按钮或外链":                   "Has child items and cannot be changed to a button or external link",
	"存在非按钮类型的子节点，不能修改为菜单":                "Has non-button child items and cannot be changed to a menu",
	"存在按钮子节点，不能修改为目录":                    "Has button child items and cannot be changed to a directory",
	"菜单与外链必须填写路径":                        "Path is required for menus and external links",
	"外链路径必须以 http://、https:// 或 iframe:http(s):// 开头": "External link path must start with http://, https://, or iframe:http(s)://",
	"按钮必须填写权限码":                          "Permission code is required for buttons",
	"按钮必须挂在菜单下":                          "Buttons must be placed under a menu",
	"上级菜单不存在":                            "Parent menu not found",
	"上级类型不合法：目录/菜单/外链只能挂在目录下，按钮只能挂在菜单下": "Invalid parent type: directories/menus/links must be under a directory, and buttons must be under a menu",
	"包含不存在或已停用的岗位":                       "Contains non-existent or disabled post",
	"只能以字母开头，包含字母、数字、下划线或中划线":            "Must start with a letter and contain only letters, digits, underscores, or hyphens",

	// 角色与用户
	"该编码为系统保留":                           "This code is reserved by the system",
	"内置角色不能修改编码":                         "Built-in role code cannot be modified",
	"内置角色不能停用":                           "Built-in role cannot be disabled",
	"内置角色不能删除":                           "Built-in role cannot be deleted",
	"管理员角色自动拥有全部权限，无需分配":                 "Administrator roles automatically have all permissions",
	"超级管理员的数据权限固定为全部":                    "Super administrator data scope is fixed to all",
	"内置管理员角色的数据权限固定为全部":                  "Built-in administrator role data scope is fixed to all",
	"已停用的角色不能分配用户":                       "Disabled role cannot be assigned to users",
	"不能操作自己的角色分配":                        "You cannot assign or unassign roles for yourself",
	"不能修改自己所属角色":                         "You cannot modify a role assigned to yourself",
	"不能关闭自己所属角色的强制 MFA 要求":               "You cannot disable required MFA on a role assigned to yourself",
	"不能停用或取消自身持有的强制 MFA 角色":              "You cannot disable or remove required MFA from a role assigned to yourself",
	"无权修改已分配给数据范围之外用户的角色":                "Not authorized to modify a role assigned to users outside your data scope",
	"不能分配超出自身权限范围的权限":                    "Cannot grant permissions outside your own permission scope",
	"不能设置超出自身范围的数据权限":                    "Cannot set data scope exceeding your own data scope",
	"无权操作超出自身权限或数据范围的角色":                 "Not authorized to manage roles exceeding your own permissions or data scope",
	"包含不存在的部门":                           "Contains non-existent department(s)",
	"不能停用自己":                             "You cannot disable your own account",
	"不能删除自己":                             "You cannot delete your own account",
	"无权操作拥有更高权限角色的用户":                    "Not authorized to manage users with higher-privilege roles",
	"不能修改自己的部门或角色":                       "You cannot modify your own department or roles",
	"不能移除自己的内置管理员角色":                     "Cannot remove yourself from a built-in admin role",
	"不能取消自己的内置管理员角色":                     "Cannot remove yourself from a built-in admin role",
	"无权将用户分配到数据范围之外的部门":                  "Not authorized to assign users to a department outside your data scope",
	"无权修改该用户的敏感联系方式":                     "Not authorized to modify this user's sensitive contact information",
	"该邮箱已被使用":                            "Email address is already in use",
	"该手机号已被使用":                           "Phone number is already in use",
	"包含不存在或已停用的角色":                       "Contains non-existent or disabled role(s)",
	"导入文件大小超过 5MB 限制":                    "Import file exceeds the 5 MB limit",
	"单次最多导入 1000 条记录":                    "A maximum of 1,000 rows can be imported at once",
	"CSV 文件格式不正确":                        "Invalid CSV file format",
	"账号(>=2位)、昵称和初始密码(>=6位)不能为空":         "Username (>=2 chars), nickname, and password (>=6 chars) are required",
	"账号(2-64位)、昵称(1-64位)和初始密码(6-64位)格式不正确": "Invalid username (2-64 chars), nickname (1-64 chars), or initial password (6-64 chars)",
	"状态仅支持 1(启用) 或 2(停用)":               "Status must be 1 (enabled) or 2 (disabled)",
	"邮箱长度不能超过 128 位":                     "Email must not exceed 128 characters",
	"备注长度不能超过 255 位":                     "Remark must not exceed 255 characters",
	"创建用户失败，请检查数据格式":                     "Failed to create user; please check the data format",

	// 租户、配置、文件、通知、消息、监控、定时任务
	"平台租户不能停用或设置过期时间":                    "Platform tenant cannot be disabled or given an expiration date",
	"平台租户不能删除":                           "Platform tenant cannot be deleted",
	"当前已在平台租户视角":                         "Already in the platform tenant context",
	"目标租户下暂无可用账号":                        "No active user found in the target tenant",
	"套餐不存在或已停用":                          "Package does not exist or is disabled",
	"包含不存在或平台专属的权限":                      "Contains non-existent or platform-only permission(s)",
	"参数值必须是整数":                           "Config value must be an integer",
	"参数值必须是 true 或 false":                "Config value must be true or false",
	"参数值必须是合法 JSON":                      "Config value must be valid JSON",
	"不支持的参数类型":                           "Unsupported config value type",
	"参数键格式不正确":                           "Invalid config key format",
	"内置参数不能修改键名或类型":                      "Built-in config key and type cannot be modified",
	"内置参数不能删除":                           "Built-in config cannot be deleted",
	"平台租户请直接修改全局参数":                      "Platform tenant should update the global config directly",
	"平台租户无覆盖项可重置":                        "Platform tenant has no overrides to reset",
	"该参数不允许租户覆盖":                         "This config does not allow tenant overrides",
	"存在租户覆盖值，不能修改参数类型":                   "Config has tenant overrides and cannot change value type",
	"文件名无效":                              "Invalid file name",
	"不支持的文件类型":                           "Unsupported file type",
	"文件内容不能为空":                           "File content cannot be empty",
	"文件大小超过限制":                           "File size exceeds the maximum limit",
	"文件内容与扩展名不匹配或存在安全风险":                 "File content does not match its extension or poses a security risk",
	"未找到可用的默认存储配置":                       "No active default storage configuration found",
	"至少保留一个默认存储配置":                       "At least one default storage configuration is required",
	"默认存储配置不能停用":                         "Default storage configuration cannot be disabled",
	"默认存储配置不能删除":                         "Default storage configuration cannot be deleted",
	"普通租户仅支持配置 S3 兼容对象存储":                "Regular tenants only support S3-compatible object storage",
	"目录前缀格式不正确（仅允许字母/数字/._- 分段，不可含 .. 或反斜杠）": "Invalid key prefix format (only letters, digits, ., _, - segments allowed; no .. or backslashes)",
	"存储配置下存在关联文件，不能修改驱动或存储路径":            "Storage configuration has existing files and cannot change driver or storage location",
	"仅支持 JPG/PNG/GIF/WebP 格式的头像图片":       "Avatar must be a JPG, PNG, GIF, or WebP image",
	"不能强制下线当前会话，请使用退出登录":                 "Cannot kick the current session; please sign out instead",
	"不能下线当前会话，请使用退出登录":                   "Cannot revoke current session; please sign out instead",
	"安全敏感缓存键不允许手动删除":                     "Security-sensitive cache keys cannot be deleted manually",
	"接收用户不存在":                            "Recipient user not found",
	"实时消息连接数已达上限":                        "Maximum number of real-time message connections reached",
	"服务正在关闭":                             "Service is shutting down",
	"包含不存在的附件":                           "Contains non-existent attachment(s)",
	"短信签名包含非法字符":                         "SMS signature contains invalid characters",
	"云厂商模板 ID 包含非法字符":                    "Provider template ID contains invalid characters",
	"smtp 驱动仅支持 email 渠道类型":              "SMTP driver only supports the email channel type",
	"不支持的通知驱动":                           "Unsupported notification driver",
	"默认通知渠道不能停用":                         "Default notification channel cannot be disabled",
	"默认渠道不可直接删除，请先切换默认渠道":                "Default channel cannot be deleted directly; switch the default channel first",
	"接收地址包含非法字符":                         "Recipient address contains invalid characters",
	"邮箱地址格式不正确":                          "Invalid email address format",
	"该消息模板已停用":                           "This notification template is disabled",
	"模板变量数量超过限制":                         "Too many template variables",
	"未注册的任务处理器":                           "Unregistered job handler",
	"任务正在执行中，请稍后再试":                      "Job is currently running; please try again later",
	"Cron 表达式格式不正确":                      "Invalid cron expression",
	"IP 地址已被限制访问":                        "Access denied from this IP address",
}

var entityEnNames = map[string]string{
	"用户":      "User",
	"账号":      "Account",
	"角色":      "Role",
	"菜单":      "Menu",
	"部门":      "Department",
	"字典类型":    "Dictionary type",
	"字典数据":    "Dictionary item",
	"会话":      "Session",
	"租户":      "Tenant",
	"套餐":      "Package",
	"资源":      "Resource",
	"接口":      "Endpoint",
	"接口文档":    "API documentation",
	"参数":      "Config",
	"文件":      "File",
	"存储配置":    "Storage configuration",
	"岗位":      "Post",
	"公告":      "Notice",
	"消息":      "Message",
	"通知渠道":    "Notification channel",
	"消息模板":    "Notification template",
	"三方登录提供商": "OAuth provider",
	"绑定账号":    "Linked account",
	"定时任务":    "Scheduled job",
}

var conflictLabelEn = map[string]string{
	"用户名":  "Username",
	"角色编码": "Role code",
	"权限码":  "Permission code",
	"字典编码": "Dictionary code",
	"字典值":  "Dictionary value",
	"租户编码": "Tenant code",
	"套餐名称": "Package name",
	"参数键":  "Config key",
	"存储名称": "Storage name",
	"岗位编码": "Post code",
	"任务名称": "Job name",
	"渠道编码": "Channel code",
	"邮箱":   "Email",
	"手机号":  "Phone number",
}

var (
	reNotFound          = regexp.MustCompile(`^(.+)不存在$`)
	reConflict          = regexp.MustCompile(`^(用户名|角色编码|权限码|字典编码|字典值|租户编码|套餐名称|参数键|存储名称|岗位编码|任务名称|渠道编码|邮箱|手机号)\s+(.+)\s+已存在$`)
	reLoginLocked       = regexp.MustCompile(`^登录失败次数过多，请\s+(\d+)\s+分钟后再试$`)
	reVerifyPwdLocked   = regexp.MustCompile(`^密码验证失败次数过多，请\s+(\d+)\s+分钟后再试$`)
	reRoleAssigned      = regexp.MustCompile(`^角色已分配给\s+(\d+)\s+个用户，不能删除$`)
	rePostAssigned      = regexp.MustCompile(`^岗位已分配给\s+(\d+)\s+个用户，不能删除$`)
	rePackageInUse      = regexp.MustCompile(`^套餐正在被\s+(\d+)\s+个租户使用，不能删除$`)
	reStorageInUse      = regexp.MustCompile(`^存储配置下仍有\s+(\d+)\s+个文件引用，不能删除$`)
	reTenantMaxUsers    = regexp.MustCompile(`^当前租户账号数已达上限（(\d+)）$`)
	reDictOverridden    = regexp.MustCompile(`^字典编码\s+(.+)\s+已被当前租户覆盖$`)
	reDictConflictPlat  = regexp.MustCompile(`^字典编码\s+(.+)\s+与平台字典冲突$`)
	reDriverSMSOnly     = regexp.MustCompile(`^([a-zA-Z0-9_-]+)\s+驱动仅支持 sms 渠道类型$`)
	reTemplateConflict  = regexp.MustCompile(`^模板\s+(.+)\s+\(([^)]+)\)\s+已存在$`)
	reSendFailed        = regexp.MustCompile(`^发送失败：(.+)$`)
	reBuiltinRoleOp     = regexp.MustCompile(`^无权操作内置角色：(.+)$`)
	reAuthURLFailed     = regexp.MustCompile(`^生成授权地址失败：(.+)$`)
	reOAuthAuthFailed   = regexp.MustCompile(`^三方登录认证失败：(.+)$`)
	reOAuthVerifyFailed = regexp.MustCompile(`^三方授权验证失败：(.+)$`)
	reImportRowLimit    = regexp.MustCompile(`^单次最多导入\s+(\d+)\s+条记录$`)
	reUnassignable      = regexp.MustCompile(`^包含不可分配的权限：(.+)$`)
	reNoAssignRole      = regexp.MustCompile(`^无权分配角色：(.+)$`)
	rePwdMinLen         = regexp.MustCompile(`^密码长度不能少于\s+(\d+)\s+位$`)
	rePwdHistory        = regexp.MustCompile(`^新密码不能与最近\s+(\d+)\s+次使用过的密码(?:相同|重复)$`)
	reMaxLen            = regexp.MustCompile(`^长度不能超过\s+(\d+)$`)
)

// TranslateMessage 根据语言翻译错误与业务消息；zh-CN 或未命中时原样返回。
func TranslateMessage(locale, msg string) string {
	if msg == "" || Normalize(locale) != LocaleEnUS {
		return msg
	}
	if en, ok := exactEnMessages[msg]; ok {
		return en
	}
	if m := reNotFound.FindStringSubmatch(msg); len(m) == 2 {
		if name, ok := entityEnNames[m[1]]; ok {
			return name + " not found"
		}
		return m[1] + " not found"
	}
	if m := reConflict.FindStringSubmatch(msg); len(m) == 3 {
		return fmt.Sprintf("%s %s already exists", conflictLabelEn[m[1]], m[2])
	}
	if m := reLoginLocked.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Too many failed login attempts, please try again in %s minutes", m[1])
	}
	if m := reVerifyPwdLocked.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Too many failed password verification attempts, please try again in %s minutes", m[1])
	}
	if m := reRoleAssigned.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Role is assigned to %s user(s) and cannot be deleted", m[1])
	}
	if m := rePostAssigned.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Post is assigned to %s user(s) and cannot be deleted", m[1])
	}
	if m := rePackageInUse.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Package is used by %s tenant(s) and cannot be deleted", m[1])
	}
	if m := reStorageInUse.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Storage configuration is still referenced by %s file(s) and cannot be deleted", m[1])
	}
	if m := reTenantMaxUsers.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Tenant user limit (%s) has been reached", m[1])
	}
	if m := reDictOverridden.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Dictionary code %s is already overridden by the current tenant", m[1])
	}
	if m := reDictConflictPlat.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Dictionary code %s conflicts with a platform dictionary", m[1])
	}
	if m := reDriverSMSOnly.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Driver %s only supports the sms channel type", m[1])
	}
	if m := reTemplateConflict.FindStringSubmatch(msg); len(m) == 3 {
		return fmt.Sprintf("Template %s (%s) already exists", m[1], m[2])
	}
	if m := reSendFailed.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Send failed: %s", m[1])
	}
	if m := reBuiltinRoleOp.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Not authorized to manage built-in role: %s", m[1])
	}
	if m := reAuthURLFailed.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Failed to build authorization URL: %s", m[1])
	}
	if m := reOAuthAuthFailed.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Third-party authentication failed: %s", m[1])
	}
	if m := reOAuthVerifyFailed.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Third-party authorization verification failed: %s", m[1])
	}
	if m := reImportRowLimit.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("A maximum of %s rows can be imported at once", m[1])
	}
	if m := reUnassignable.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Contains unassignable permission: %s", m[1])
	}
	if m := reNoAssignRole.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Not authorized to assign role: %s", m[1])
	}
	if m := rePwdMinLen.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("Password must be at least %s characters", m[1])
	}
	if m := rePwdHistory.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("New password cannot reuse any of your last %s passwords", m[1])
	}
	if m := reMaxLen.FindStringSubmatch(msg); len(m) == 2 {
		return fmt.Sprintf("must be at most %s characters", m[1])
	}
	return msg
}
