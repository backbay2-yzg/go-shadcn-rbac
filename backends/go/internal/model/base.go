package model

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"

	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/types"
)

// 状态常量。
const (
	StatusEnabled  int16 = 1
	StatusDisabled int16 = 2
)

// 数据权限范围。
const (
	DataScopeAll          = "all"
	DataScopeDeptAndChild = "dept_and_child"
	DataScopeDept         = "dept"
	DataScopeSelf         = "self"
	DataScopeCustom       = "custom"
)

// 内置角色编码。
const (
	RoleSuperAdmin  = "super_admin"
	RoleTenantAdmin = "tenant_admin"
)

// 权限类型。
const (
	PermDir    = "dir"
	PermMenu   = "menu"
	PermButton = "button"
	PermLink   = "link"
)

// IDField 仅含雪花主键的基类（适用于无 updated_at 的日志与会话表），创建时自动生成雪花 ID。
type IDField struct {
	ID types.ID `gorm:"primaryKey;autoIncrement:false" json:"id"`
}

func (f *IDField) BeforeCreate(*gorm.DB) error {
	return ensureID(&f.ID)
}

// Base 主键与时间戳。创建时自动生成雪花 ID。
type Base struct {
	ID        types.ID  `gorm:"primaryKey;autoIncrement:false" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func ensureID(id *types.ID) error {
	if *id == 0 {
		*id = idgen.Next()
	}
	return nil
}

func (b *Base) BeforeCreate(*gorm.DB) error {
	return ensureID(&b.ID)
}

// SoftDelete 毫秒时间戳软删除，0 表示未删除。
type SoftDelete struct {
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli;default:0" json:"-"`
}

// TenantScoped 租户字段。含此字段的模型会被自动按租户过滤。
type TenantScoped struct {
	TenantID types.ID `gorm:"not null" json:"-"`
}
