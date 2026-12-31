package auth

import (
	"time"

	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

type LoginRequest struct {
	TenantCode  string `json:"tenantCode" binding:"max=64"`
	Username    string `json:"username" binding:"required,max=64"`
	Password    string `json:"password" binding:"required,max=72"`
	CaptchaID   string `json:"captchaId" binding:"max=128"`
	CaptchaCode string `json:"captchaCode" binding:"max=2048"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required,min=1,max=512"`
}

type UpdateProfileRequest struct {
	Nickname string  `json:"nickname" binding:"required,max=64"`
	Email    string  `json:"email" binding:"omitempty,email,max=128"`
	Phone    string  `json:"phone" binding:"omitempty,phone,max=32"`
	Avatar   string  `json:"avatar" binding:"max=512"`
	Gender   int16   `json:"gender" binding:"gte=0,lte=2"`
	Locale   *string `json:"locale" binding:"omitempty,locale"`
	Timezone *string `json:"timezone" binding:"omitempty,max=64"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword" binding:"required,max=72"`
	NewPassword string `json:"newPassword" binding:"required,min=6,max=64"`
}

type VerifyPasswordRequest struct {
	Password string `json:"password" binding:"required,min=1,max=72"`
}

type UserProfile struct {
	ID               types.ID `json:"id"`
	Username         string   `json:"username"`
	Nickname         string   `json:"nickname"`
	Email            string   `json:"email"`
	Phone            string   `json:"phone"`
	Avatar           string   `json:"avatar"`
	Gender           int16    `json:"gender"`
	Locale           string   `json:"locale"`
	Timezone         string   `json:"timezone"`
	DeptID           types.ID `json:"deptId"`
	DeptName         string   `json:"deptName"`
	MustChangePwd    bool     `json:"mustChangePwd"`
	MFASetupRequired bool     `json:"mfaSetupRequired,omitempty"`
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
	Impersonated bool        `json:"impersonated,omitempty"`
}

type MenuItem struct {
	ID        types.ID    `json:"id"`
	ParentID  types.ID    `json:"parentId"`
	Type      string      `json:"type"`
	Title     string      `json:"title"`
	I18nKey   string      `json:"i18nKey"`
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

type AvatarUploadResult struct {
	Avatar string `json:"avatar"`
}

type MySessionDTO struct {
	ID           types.ID  `json:"id"`
	UserID       types.ID  `json:"userId"`
	Username     string    `json:"username"`
	IP           string    `json:"ip"`
	UserAgent    string    `json:"userAgent"`
	LastActiveAt time.Time `json:"lastActiveAt"`
	ExpiresAt    time.Time `json:"expiresAt"`
	CreatedAt    time.Time `json:"createdAt"`
	Current      bool      `json:"current"`
}

type MyLoginLogQuery struct {
	query.PageQuery
}

type MyLoginLogDTO struct {
	ID        types.ID  `json:"id"`
	Username  string    `json:"username"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	Status    int16     `json:"status"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}
