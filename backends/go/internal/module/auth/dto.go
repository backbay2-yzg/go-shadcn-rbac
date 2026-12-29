package auth

import (
	"rbac/server/internal/pkg/types"
)

type LoginRequest struct {
	TenantCode string `json:"tenantCode" binding:"max=64"`
	Username   string `json:"username" binding:"required,max=64"`
	Password   string `json:"password" binding:"required,max=64"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

type UpdateProfileRequest struct {
	Nickname string `json:"nickname" binding:"required,max=64"`
	Email    string `json:"email" binding:"omitempty,email,max=128"`
	Phone    string `json:"phone" binding:"max=32"`
	Avatar   string `json:"avatar" binding:"max=512"`
	Gender   int16  `json:"gender" binding:"gte=0,lte=2"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword" binding:"required"`
	NewPassword string `json:"newPassword" binding:"required,min=6,max=64"`
}

type UserProfile struct {
	ID       types.ID `json:"id"`
	Username string   `json:"username"`
	Nickname string   `json:"nickname"`
	Email    string   `json:"email"`
	Phone    string   `json:"phone"`
	Avatar   string   `json:"avatar"`
	Gender   int16    `json:"gender"`
	DeptID   types.ID `json:"deptId"`
	DeptName string   `json:"deptName"`
}

type TenantBrief struct {
	ID         types.ID `json:"id"`
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	IsPlatform bool     `json:"isPlatform"`
}

type CurrentUser struct {
	User         UserProfile `json:"user"`
	Tenant       TenantBrief `json:"tenant"`
	Roles        []string    `json:"roles"`
	Permissions  []string    `json:"permissions"`
	IsSuperAdmin bool        `json:"isSuperAdmin"`
}

type MenuItem struct {
	ID        types.ID    `json:"id"`
	ParentID  types.ID    `json:"parentId"`
	Type      string      `json:"type"`
	Title     string      `json:"title"`
	Path      string      `json:"path"`
	Icon      string      `json:"icon"`
	Sort      int         `json:"sort"`
	Visible   bool        `json:"visible"`
	KeepAlive bool        `json:"keepAlive"`
	Children  []*MenuItem `json:"children"`
}

func (m *MenuItem) NodeID() types.ID       { return m.ID }
func (m *MenuItem) NodeParentID() types.ID { return m.ParentID }
func (m *MenuItem) NodeSort() int          { return m.Sort }
func (m *MenuItem) AddChild(c *MenuItem)   { m.Children = append(m.Children, c) }
