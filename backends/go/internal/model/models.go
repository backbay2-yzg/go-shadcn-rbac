package model

import (
	"time"

	"rbac/server/internal/pkg/types"
)

// ---------------- 全局表 ----------------

type TenantPackage struct {
	Base
	SoftDelete
	Name   string
	Status int16
	Remark string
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

type DictType struct {
	Base
	SoftDelete
	Code   string
	Name   string
	Status int16
	Remark string
}

func (DictType) TableName() string { return "sys_dict_type" }

type DictData struct {
	Base
	SoftDelete
	TypeCode string
	Label    string
	Value    string
	TagType  string
	Sort     int
	Status   int16
	Remark   string
}

func (DictData) TableName() string { return "sys_dict_data" }

// ---------------- 租户表 ----------------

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

type User struct {
	Base
	SoftDelete
	TenantScoped
	DeptID       types.ID
	Username     string
	PasswordHash string
	Nickname     string
	Email        string
	Phone        string
	Avatar       string
	Gender       int16
	Status       int16
	Remark       string
	LastLoginAt  *time.Time
	LastLoginIP  string `gorm:"column:last_login_ip"`
	CreatedBy    types.ID
}

func (User) TableName() string { return "sys_user" }

type Role struct {
	Base
	SoftDelete
	TenantScoped
	Code      string
	Name      string
	DataScope string
	Sort      int
	Status    int16
	Builtin   bool
	Remark    string
	CreatedBy types.ID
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
	RefreshTokenHash string
	IP               string `gorm:"column:ip"`
	UserAgent        string
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	LastActiveAt     time.Time
	CreatedAt        time.Time
}

func (UserSession) TableName() string { return "sys_user_session" }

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

func (LoginLog) TableName() string { return "sys_login_log" }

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

func (OperationLog) TableName() string { return "sys_operation_log" }
