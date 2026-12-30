package model

import (
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/pkg/types"
)

// ---------------- 全局表 ----------------

type TenantPackage struct {
	Base
	SoftDelete
	Name     string
	Status   int16
	MaxUsers int
	Remark   string
}

func (TenantPackage) TableName() string { return "sys_tenant_package" }

type TenantPackagePermission struct {
	PackageID    types.ID `gorm:"primaryKey;autoIncrement:false"`
	PermissionID types.ID `gorm:"primaryKey;autoIncrement:false"`
}

func (TenantPackagePermission) TableName() string { return "sys_tenant_package_permission" }

type Tenant struct {
	Base
	SoftDelete
	Code         string
	Name         string
	PackageID    types.ID
	ContactName  string
	ContactPhone string
	Status       int16
	MaxUsers     int
	ExpireAt     *time.Time
	Remark       string
}

func (Tenant) TableName() string { return "sys_tenant" }

// Active 租户是否可用（启用且未过期）。
func (t *Tenant) Active(now time.Time) bool {
	if t.Status != StatusEnabled {
		return false
	}
	return t.ExpireAt == nil || now.Before(*t.ExpireAt)
}

type Permission struct {
	Base
	SoftDelete
	ParentID     types.ID
	Type         string
	Title        string
	I18nKey      string
	Code         string
	Path         string
	Icon         string
	Sort         int
	Visible      bool
	KeepAlive    bool
	PlatformOnly bool
	Feature      string
	Status       int16
}

func (Permission) TableName() string { return "sys_permission" }

type SysConfig struct {
	Base
	SoftDelete
	ConfigKey     string
	Name          string
	ConfigValue   *string
	ValueType     string
	GroupName     string
	Overridable   bool
	PublicVisible bool
	Builtin       bool
	Remark        string
}

func (SysConfig) TableName() string { return "sys_config" }

func (c *SysConfig) ValueString() string {
	if c.ConfigValue == nil {
		return ""
	}
	return *c.ConfigValue
}

type SysJob struct {
	Base
	SoftDelete
	Name      string
	Handler   string
	CronExpr  string
	Param     string
	Status    int16
	Remark    string
	LastRunAt *time.Time
	CreatedBy types.ID
}

func (SysJob) TableName() string { return "sys_job" }

type SysJobLog struct {
	ID          types.ID `gorm:"primaryKey;autoIncrement:false"`
	JobID       types.ID
	JobName     string
	Handler     string
	Param       string
	TriggerType string
	Status      int16
	Message     *string
	DurationMs  int
	StartedAt   time.Time
	FinishedAt  *time.Time
}

func (SysJobLog) TableName() string            { return "sys_job_log" }
func (m *SysJobLog) BeforeCreate(*gorm.DB) error { return ensureID(&m.ID) }

// @rbac-gen:global-models

// ---------------- 租户表 ----------------

type TenantConfig struct {
	Base
	TenantScoped
	ConfigKey   string
	ConfigValue *string
	UpdatedBy   types.ID
}

func (TenantConfig) TableName() string { return "sys_tenant_config" }

func (c *TenantConfig) ValueString() string {
	if c.ConfigValue == nil {
		return ""
	}
	return *c.ConfigValue
}

type DictType struct {
	Base
	SoftDelete
	TenantScoped
	Code        string
	Name        string
	Status      int16
	Builtin     bool
	Overridable bool
	Remark      string
}

func (DictType) TableName() string { return "sys_dict_type" }

type DictData struct {
	Base
	SoftDelete
	TenantScoped
	TypeCode string
	Label    string
	I18nKey  string
	Value    string
	TagType  string
	Sort     int
	Status   int16
	Remark   string
}

func (DictData) TableName() string { return "sys_dict_data" }

type StorageConfig struct {
	Base
	SoftDelete
	TenantScoped
	Name       string
	Driver     string
	IsDefault  bool
	ConfigJSON *string `gorm:"column:config_json" json:"-"`
	Status     int16
	Remark     string
}

func (StorageConfig) TableName() string { return "sys_storage_config" }

type SysFile struct {
	Base
	SoftDelete
	TenantScoped
	StorageID    types.ID
	Driver       string
	ObjectKey    string
	OriginalName string
	Ext          string
	MimeType     string
	Size         int64
	SHA256       string `gorm:"column:sha256"`
	BizType      string
	DeptID       types.ID
	CreatedBy    types.ID
}

func (SysFile) TableName() string { return "sys_file" }

type Notice struct {
	Base
	SoftDelete
	TenantScoped
	Title         string
	NoticeType    string
	Content       *string
	AttachmentIDs *string `gorm:"column:attachment_ids"`
	Status        int16
	PublishedAt   *time.Time
	CreatedBy     types.ID
}

func (Notice) TableName() string { return "sys_notice" }

type NoticeRead struct {
	TenantScoped
	NoticeID types.ID  `gorm:"primaryKey;autoIncrement:false"`
	UserID   types.ID  `gorm:"primaryKey;autoIncrement:false"`
	ReadAt   time.Time
}

func (NoticeRead) TableName() string { return "sys_notice_read" }

type Message struct {
	Base
	SoftDelete
	TenantScoped
	UserID     types.ID
	SenderID   types.ID
	SenderName string
	Category   string
	Title      string
	Content    *string
	ReadAt     *time.Time
}

func (Message) TableName() string { return "sys_message" }

type NotifyChannel struct {
	Base
	SoftDelete
	TenantScoped
	Code        string
	Name        string
	ChannelType string
	Driver      string
	ConfigJSON  *string `gorm:"column:config_json" json:"-"`
	IsDefault   bool
	Status      int16
	Remark      string
}

func (NotifyChannel) TableName() string { return "sys_notify_channel" }

type NotifyTemplate struct {
	Base
	SoftDelete
	TenantScoped
	Code               string
	Locale             string
	ChannelType        string
	Name               string
	Subject            string
	Content            *string
	SignName           string
	ProviderTemplateID string
	Status             int16
	Remark             string
}

func (NotifyTemplate) TableName() string { return "sys_notify_template" }

type NotifyLog struct {
	ID           types.ID `gorm:"primaryKey;autoIncrement:false"`
	TenantScoped
	ChannelType  string
	Driver       string
	TemplateCode string
	Locale       string
	Recipient    string
	Subject      string
	Content      *string
	Status       int16
	ErrorMessage string
	CreatedAt    time.Time
}

func (NotifyLog) TableName() string              { return "sys_notify_log" }
func (m *NotifyLog) BeforeCreate(*gorm.DB) error { return ensureID(&m.ID) }

type UserSocial struct {
	Base
	TenantScoped
	UserID   types.ID
	Provider string
	OpenID   string
	UnionID  string
	Nickname string
	Email    string
	Avatar   string
}

func (UserSocial) TableName() string { return "sys_user_social" }

type UserMFA struct {
	UserID            types.ID `gorm:"primaryKey;autoIncrement:false"`
	TenantScoped
	SecretEnc         *string `json:"-"`
	RecoveryCodesJSON *string `json:"-"`
	Enabled           bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (UserMFA) TableName() string { return "sys_user_mfa" }

type APIAccessLog struct {
	ID           types.ID `gorm:"primaryKey;autoIncrement:false"`
	TenantScoped
	UserID       types.ID
	Username     string
	Method       string
	Path         string
	StatusCode   int
	LatencyMs    int
	IP           string `gorm:"column:ip"`
	UserAgent    string
	RequestID    string
	TraceID      string
	ErrorMessage string
	CreatedAt    time.Time
}

func (APIAccessLog) TableName() string              { return "sys_api_log" }
func (m *APIAccessLog) BeforeCreate(*gorm.DB) error { return ensureID(&m.ID) }

// @rbac-gen:tenant-models

type Dept struct {
	Base
	SoftDelete
	TenantScoped
	ParentID  types.ID
	Ancestors string
	Name      string
	Sort      int
	Leader    string
	Phone     string
	Email     string
	Status    int16
	CreatedBy types.ID
}

func (Dept) TableName() string { return "sys_dept" }

type Post struct {
	Base
	SoftDelete
	TenantScoped
	Code      string
	Name      string
	Sort      int
	Status    int16
	Remark    string
	CreatedBy types.ID
}

func (Post) TableName() string { return "sys_post" }

type UserPost struct {
	TenantScoped
	UserID types.ID `gorm:"primaryKey;autoIncrement:false"`
	PostID types.ID `gorm:"primaryKey;autoIncrement:false"`
}

func (UserPost) TableName() string { return "sys_user_post" }

type User struct {
	Base
	SoftDelete
	TenantScoped
	DeptID        types.ID
	Username      string
	PasswordHash  string `json:"-"`
	Nickname      string
	Email         string
	Phone         string
	Avatar        string
	Gender        int16
	Locale        string
	Timezone      string
	Status        int16
	Remark        string
	LastLoginAt   *time.Time
	LastLoginIP   string `gorm:"column:last_login_ip"`
	PwdChangedAt  *time.Time
	MustChangePwd bool
	CreatedBy     types.ID
}

func (User) TableName() string { return "sys_user" }

type UserPasswordHistory struct {
	ID           types.ID `gorm:"primaryKey;autoIncrement:false"`
	TenantScoped
	UserID       types.ID
	PasswordHash string `json:"-"`
	CreatedAt    time.Time
}

func (UserPasswordHistory) TableName() string              { return "sys_user_password_history" }
func (m *UserPasswordHistory) BeforeCreate(*gorm.DB) error { return ensureID(&m.ID) }

type Role struct {
	Base
	SoftDelete
	TenantScoped
	Code       string
	Name       string
	DataScope  string
	Sort       int
	Status     int16
	Builtin    bool
	RequireMFA bool
	Remark     string
	CreatedBy  types.ID
}

func (Role) TableName() string { return "sys_role" }

type UserRole struct {
	TenantScoped
	UserID types.ID `gorm:"primaryKey;autoIncrement:false"`
	RoleID types.ID `gorm:"primaryKey;autoIncrement:false"`
}

func (UserRole) TableName() string { return "sys_user_role" }

type RolePermission struct {
	TenantScoped
	RoleID       types.ID `gorm:"primaryKey;autoIncrement:false"`
	PermissionID types.ID `gorm:"primaryKey;autoIncrement:false"`
}

func (RolePermission) TableName() string { return "sys_role_permission" }

type RoleDept struct {
	TenantScoped
	RoleID types.ID `gorm:"primaryKey;autoIncrement:false"`
	DeptID types.ID `gorm:"primaryKey;autoIncrement:false"`
}

func (RoleDept) TableName() string { return "sys_role_dept" }

type UserSession struct {
	ID               types.ID `gorm:"primaryKey;autoIncrement:false"`
	TenantScoped
	UserID           types.ID
	Username         string
	RefreshTokenHash string `json:"-"`
	IP               string `gorm:"column:ip"`
	UserAgent        string
	Impersonated     bool
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	LastActiveAt     time.Time
	CreatedAt        time.Time
}

func (UserSession) TableName() string              { return "sys_user_session" }
func (m *UserSession) BeforeCreate(*gorm.DB) error { return ensureID(&m.ID) }

type LoginLog struct {
	ID        types.ID `gorm:"primaryKey;autoIncrement:false"`
	TenantScoped
	UserID    types.ID
	Username  string
	IP        string `gorm:"column:ip"`
	UserAgent string
	Status    int16
	Message   string
	CreatedAt time.Time
}

func (LoginLog) TableName() string              { return "sys_login_log" }
func (m *LoginLog) BeforeCreate(*gorm.DB) error { return ensureID(&m.ID) }

type OperationLog struct {
	ID           types.ID `gorm:"primaryKey;autoIncrement:false"`
	TenantScoped
	UserID       types.ID
	Username     string
	Method       string
	Path         string
	Operation    string
	Permission   string
	StatusCode   int
	BizCode      int
	LatencyMs    int
	IP           string `gorm:"column:ip"`
	UserAgent    string
	RequestBody  *string
	ErrorMessage string
	CreatedAt    time.Time
}

func (OperationLog) TableName() string              { return "sys_operation_log" }
func (m *OperationLog) BeforeCreate(*gorm.DB) error { return ensureID(&m.ID) }
