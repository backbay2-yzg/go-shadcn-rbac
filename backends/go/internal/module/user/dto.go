package user

import (
	"time"

	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

type ListQuery struct {
	query.PageQuery
	Keyword string   `form:"keyword"`
	Status  int16    `form:"status" binding:"omitempty,oneof=1 2"`
	DeptID  types.ID `form:"deptId"`
	PostID  types.ID `form:"postId"`
}

type UpdateRequest struct {
	Nickname string     `json:"nickname" binding:"required,max=64"`
	DeptID   types.ID   `json:"deptId"`
	Email    *string    `json:"email" binding:"omitempty,max=128"`
	Phone    *string    `json:"phone" binding:"omitempty,max=32"`
	Gender   int16      `json:"gender" binding:"gte=0,lte=2"`
	Locale   *string    `json:"locale" binding:"omitempty,locale"`
	Timezone *string    `json:"timezone" binding:"omitempty,max=64"`
	Status   int16      `json:"status" binding:"required,oneof=1 2"`
	Remark   string     `json:"remark" binding:"max=255"`
	RoleIDs  []types.ID `json:"roleIds" binding:"max=100"`
	PostIDs  []types.ID `json:"postIds" binding:"max=100"`
}

type CreateRequest struct {
	UpdateRequest
	Username string `json:"username" binding:"required,min=2,max=64"`
	Password string `json:"password" binding:"required,min=6,max=64"`
}

type ResetPasswordRequest struct {
	Password string `json:"password" binding:"required,min=6,max=64"`
}

type StatusRequest struct {
	Status int16 `json:"status" binding:"required,oneof=1 2"`
}

type RoleOption struct {
	ID   types.ID `json:"id"`
	Code string   `json:"code"`
	Name string   `json:"name"`
}

type PostOption struct {
	ID   types.ID `json:"id"`
	Code string   `json:"code"`
	Name string   `json:"name"`
}

type UserDTO struct {
	ID          types.ID     `json:"id"`
	DeptID      types.ID     `json:"deptId"`
	DeptName    string       `json:"deptName"`
	Username    string       `json:"username"`
	Nickname    string       `json:"nickname"`
	Email       string       `json:"email"`
	Phone       string       `json:"phone"`
	Avatar      string       `json:"avatar"`
	Gender      int16        `json:"gender"`
	Locale      string       `json:"locale"`
	Timezone    string       `json:"timezone"`
	Status      int16        `json:"status"`
	Remark      string       `json:"remark"`
	Roles       []RoleOption `json:"roles"`
	Posts       []PostOption `json:"posts"`
	LastLoginAt *time.Time   `json:"lastLoginAt"`
	LastLoginIP string       `json:"lastLoginIp"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
}
