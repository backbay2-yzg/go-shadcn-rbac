package tenant

import (
	"time"

	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

type ListQuery struct {
	query.PageQuery
	Keyword string `form:"keyword"`
	Status  int16  `form:"status" binding:"omitempty,oneof=1 2"`
}

type UpdateRequest struct {
	Name         string     `json:"name" binding:"required,max=128"`
	PackageID    types.ID   `json:"packageId"`
	ContactName  string     `json:"contactName" binding:"max=64"`
	ContactPhone string     `json:"contactPhone" binding:"omitempty,phone,max=32"`
	Status       int16      `json:"status" binding:"required,oneof=1 2"`
	MaxUsers     int        `json:"maxUsers" binding:"min=0"`
	ExpireAt     *time.Time `json:"expireAt"`
	Remark       string     `json:"remark" binding:"max=255"`
}

type CreateRequest struct {
	UpdateRequest
	Code          string `json:"code" binding:"required,min=2,max=32,slug"`
	AdminUsername string `json:"adminUsername" binding:"required,min=2,max=64"`
	AdminPassword string `json:"adminPassword" binding:"required,min=6,max=64"`
}

type TenantDTO struct {
	ID                types.ID   `json:"id"`
	Code              string     `json:"code"`
	Name              string     `json:"name"`
	PackageID         types.ID   `json:"packageId"`
	PackageName       string     `json:"packageName"`
	ContactName       string     `json:"contactName"`
	ContactPhone      string     `json:"contactPhone"`
	Status            int16      `json:"status"`
	MaxUsers          int        `json:"maxUsers"`
	EffectiveMaxUsers int        `json:"effectiveMaxUsers"`
	UserCount         int64      `json:"userCount"`
	ExpireAt          *time.Time `json:"expireAt"`
	Remark            string     `json:"remark"`
	IsPlatform        bool       `json:"isPlatform"`
	CreatedAt         time.Time  `json:"createdAt"`
}

type PackageListQuery struct {
	query.PageQuery
	Keyword string `form:"keyword"`
}

type PackageSaveRequest struct {
	Name          string     `json:"name" binding:"required,max=64"`
	Status        int16      `json:"status" binding:"required,oneof=1 2"`
	MaxUsers      int        `json:"maxUsers" binding:"min=0"`
	Remark        string     `json:"remark" binding:"max=255"`
	PermissionIDs []types.ID `json:"permissionIds" binding:"required,max=2000"`
}

type PackageDTO struct {
	ID            types.ID   `json:"id"`
	Name          string     `json:"name"`
	Status        int16      `json:"status"`
	MaxUsers      int        `json:"maxUsers"`
	Remark        string     `json:"remark"`
	PermissionIDs []types.ID `json:"permissionIds"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type OptionDTO struct {
	ID    types.ID `json:"id"`
	Label string   `json:"label"`
}
