package role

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

type SaveRequest struct {
	Code       string `json:"code" binding:"required,min=2,max=64,code"`
	Name       string `json:"name" binding:"required,max=64"`
	Sort       int    `json:"sort"`
	Status     int16  `json:"status" binding:"required,oneof=1 2"`
	RequireMFA bool   `json:"requireMfa"`
	Remark     string `json:"remark" binding:"max=255"`
}

type PermissionsRequest struct {
	PermissionIDs []types.ID `json:"permissionIds" binding:"required,max=2000"`
}

type DataScopeDTO struct {
	DataScope string     `json:"dataScope" binding:"required,oneof=all dept_and_child dept self custom"`
	DeptIDs   []types.ID `json:"deptIds"`
}

type RoleDTO struct {
	ID         types.ID  `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	DataScope  string    `json:"dataScope"`
	Sort       int       `json:"sort"`
	Status     int16     `json:"status"`
	Builtin    bool      `json:"builtin"`
	RequireMFA bool      `json:"requireMfa"`
	Remark     string    `json:"remark"`
	CreatedAt  time.Time `json:"createdAt"`
}

type OptionDTO struct {
	ID   types.ID `json:"id"`
	Code string   `json:"code"`
	Name string   `json:"name"`
}
