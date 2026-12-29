package auth

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/tree"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
	"rbac/server/internal/service/session"
)

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

// Login 登录：识别租户 -> 限流 -> 校验账号密码 -> 创建会话。
func (s *Service) Login(ctx context.Context, req *LoginRequest, ip, ua string) (*session.TokenPair, error) {
	t, err := s.app.Tenants.ResolveForLogin(ctx, req.TenantCode)
	if err != nil {
		return nil, err
	}
	ctx = ctxkit.WithTenant(ctx, t.ID)
	if s.app.Tenants.Enabled() && !t.Active(time.Now()) {
		s.loginLog(ctx, 0, req.Username, ip, ua, false, "租户已停用或已过期")
		return nil, errs.ErrTenantDisabled
	}

	sec := s.app.Cfg.Security
	failKey := "login:fail:" + t.ID.String() + ":" + req.Username
	if v, ok, _ := s.app.Cache.Get(ctx, failKey); ok && atoi(v) >= sec.LoginMaxFailures {
		s.loginLog(ctx, 0, req.Username, ip, ua, false, "失败次数过多，已锁定")
		return nil, errs.ErrTooManyRequests.WithMsg("登录失败次数过多，请 %d 分钟后再试", int(sec.LoginLockTime.Minutes()))
	}

	var u model.User
	err = db.From(ctx).Where("username = ?", req.Username).First(&u).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err != nil || !security.CheckPassword(u.PasswordHash, req.Password) {
		_, _ = s.app.Cache.Incr(ctx, failKey, sec.LoginLockTime)
		s.loginLog(ctx, u.ID, req.Username, ip, ua, false, "账号或密码错误")
		return nil, errs.ErrBadCredentials
	}
	if u.Status != model.StatusEnabled {
		s.loginLog(ctx, u.ID, req.Username, ip, ua, false, "账号已停用")
		return nil, errs.ErrUserDisabled
	}
	_ = s.app.Cache.Del(ctx, failKey)

	now := time.Now().UTC()
	db.From(ctx).Model(&model.User{}).Where("id = ?", u.ID).
		Updates(map[string]any{"last_login_at": now, "last_login_ip": ip})

	tokens, err := s.app.Session.Create(ctx, &u, ip, ua)
	if err != nil {
		return nil, err
	}
	s.loginLog(ctx, u.ID, req.Username, ip, ua, true, "登录成功")
	return tokens, nil
}

// Refresh 刷新令牌：会话有效 + 用户启用 + 租户可用。
func (s *Service) Refresh(ctx context.Context, refresh string) (*session.TokenPair, error) {
	return s.app.Session.Refresh(ctx, refresh, func(ctx context.Context, sess *model.UserSession) error {
		if err := s.app.Tenants.CheckActive(ctx, sess.TenantID); err != nil {
			return err
		}
		var u model.User
		if err := db.From(ctx).Select("id", "status").First(&u, sess.UserID).Error; err != nil {
			return errs.ErrSessionInvalid
		}
		if u.Status != model.StatusEnabled {
			return errs.ErrUserDisabled
		}
		return nil
	})
}

// Logout 吊销当前会话。
func (s *Service) Logout(ctx context.Context) error {
	id := ctxkit.IdentityFrom(ctx)
	return s.app.Session.Revoke(ctx, id.SessionID)
}

// Me 当前用户信息与权限。
func (s *Service) Me(ctx context.Context, snap *perm.Snapshot) (*CurrentUser, error) {
	id := ctxkit.IdentityFrom(ctx)
	var u model.User
	if err := db.From(ctx).First(&u, id.UserID).Error; err != nil {
		return nil, errs.ErrSessionInvalid
	}
	var deptName string
	if u.DeptID != 0 {
		var d model.Dept
		if db.From(ctx).Select("name").First(&d, u.DeptID).Error == nil {
			deptName = d.Name
		}
	}
	t, err := s.app.Tenants.Get(ctx, id.TenantID)
	if err != nil {
		return nil, err
	}
	perms := snap.Codes
	if snap.SuperAdmin {
		perms = []string{"*"}
	}
	if perms == nil {
		perms = []string{}
	}
	roles := snap.RoleCodes
	if roles == nil {
		roles = []string{}
	}
	return &CurrentUser{
		User: UserProfile{
			ID: u.ID, Username: u.Username, Nickname: u.Nickname, Email: u.Email, Phone: u.Phone,
			Avatar: u.Avatar, Gender: u.Gender, DeptID: u.DeptID, DeptName: deptName,
		},
		Tenant:       TenantBrief{ID: t.ID, Code: t.Code, Name: t.Name, IsPlatform: s.app.Tenants.IsPlatform(t.ID)},
		Roles:        roles,
		Permissions:  perms,
		IsSuperAdmin: snap.SuperAdmin,
	}, nil
}

// Menus 当前用户可见菜单树（dir / menu / link），自动补齐上级目录。
func (s *Service) Menus(ctx context.Context, snap *perm.Snapshot) ([]*MenuItem, error) {
	visible, err := s.app.Perm.VisiblePermissions(ctx, ctxkit.MustTenantID(ctx))
	if err != nil {
		return nil, err
	}
	byID := make(map[types.ID]model.Permission, len(visible))
	for _, p := range visible {
		byID[p.ID] = p
	}
	selected := map[types.ID]struct{}{}
	for _, id := range snap.PermIDs {
		p, ok := byID[id]
		if !ok || p.Type == model.PermButton {
			continue
		}
		// 补齐祖先节点
		for cur, ok := p, true; ok; cur, ok = byID[cur.ParentID] {
			if cur.Type == model.PermButton {
				break
			}
			selected[cur.ID] = struct{}{}
		}
	}
	items := make([]*MenuItem, 0, len(selected))
	for id := range selected {
		p := byID[id]
		items = append(items, &MenuItem{
			ID: p.ID, ParentID: p.ParentID, Type: p.Type, Title: p.Title, Path: p.Path, Icon: p.Icon,
			Sort: p.Sort, Visible: p.Visible, KeepAlive: p.KeepAlive, Children: []*MenuItem{},
		})
	}
	return tree.Build(items), nil
}

// UpdateProfile 修改个人资料。
func (s *Service) UpdateProfile(ctx context.Context, req *UpdateProfileRequest) error {
	return db.From(ctx).Model(&model.User{}).Where("id = ?", ctxkit.UserID(ctx)).Updates(map[string]any{
		"nickname": req.Nickname, "email": req.Email, "phone": req.Phone, "avatar": req.Avatar, "gender": req.Gender,
	}).Error
}

// ChangePassword 修改密码，成功后其他会话下线。
func (s *Service) ChangePassword(ctx context.Context, req *ChangePasswordRequest) error {
	id := ctxkit.IdentityFrom(ctx)
	var u model.User
	if err := db.From(ctx).Select("id", "password_hash").First(&u, id.UserID).Error; err != nil {
		return err
	}
	if !security.CheckPassword(u.PasswordHash, req.OldPassword) {
		return errs.Validation(errs.FieldError{Field: "oldPassword", Message: "原密码不正确"})
	}
	hash, err := security.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	if err := db.From(ctx).Model(&model.User{}).Where("id = ?", u.ID).Update("password_hash", hash).Error; err != nil {
		return err
	}
	return s.app.Session.RevokeUser(ctx, u.ID, id.SessionID)
}

func (s *Service) loginLog(ctx context.Context, uid types.ID, username, ip, ua string, ok bool, msg string) {
	status := model.StatusEnabled
	if !ok {
		status = model.StatusDisabled
	}
	if len(ua) > 500 {
		ua = ua[:500]
	}
	log := &model.LoginLog{
		ID: idgen.Next(), UserID: uid, Username: username, IP: ip, UserAgent: ua,
		Status: status, Message: msg, CreatedAt: time.Now().UTC(),
	}
	_ = db.From(ctx).Create(log).Error
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}
