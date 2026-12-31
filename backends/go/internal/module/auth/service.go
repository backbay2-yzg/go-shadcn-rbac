package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/module/file"
	"rbac/server/internal/module/user"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/strx"
	"rbac/server/internal/pkg/tree"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
	"rbac/server/internal/service/session"
)

// dummyPasswordHash 用于账号不存在时执行恒定时间 bcrypt 比对，消除用户名枚举计时侧信道（cost=10）。
const dummyPasswordHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

// LoginFailKey 生成规范化（小写用户名）的登录失败计数缓存键。
func LoginFailKey(tid types.ID, username string) string {
	return "login:fail:" + tid.String() + ":" + strings.ToLower(strings.TrimSpace(username))
}

// Login 登录：识别租户 -> 限流 -> 校验账号密码 -> MFA / 创建会话。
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
	failKey := LoginFailKey(t.ID, req.Username)
	failCount := 0
	if v, ok, _ := s.app.Cache.Get(ctx, failKey); ok {
		failCount = atoi(v)
	}
	if failCount >= sec.LoginMaxFailures {
		s.loginLog(ctx, 0, req.Username, ip, ua, false, "失败次数过多，已锁定")
		return nil, errs.ErrTooManyRequests.WithMsg("登录失败次数过多，请 %d 分钟后再试", int(sec.LoginLockTime.Minutes()))
	}

	mode := s.app.Configs.String(ctx, "security.captcha.mode", "off")
	afterFailures := s.app.Configs.Int(ctx, "security.captcha.afterFailures", 3)
	needCaptcha := mode == "always" || (mode == "afterFailures" && failCount >= afterFailures)
	if needCaptcha && !s.app.Captcha.Verify(ctx, req.CaptchaID, req.CaptchaCode, ip) {
		s.loginLog(ctx, 0, req.Username, ip, ua, false, "验证码错误或已过期")
		return nil, errs.ErrInvalidCaptcha
	}

	var u model.User
	err = db.From(ctx).Where("username = ?", req.Username).First(&u).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err != nil {
		// 恒定时间 dummy bcrypt，防止通过响应耗时枚举账号是否存在
		_ = security.CheckPassword(dummyPasswordHash, req.Password)
		_, _ = s.app.Cache.Incr(ctx, failKey, sec.LoginLockTime)
		s.loginLog(ctx, 0, req.Username, ip, ua, false, "账号或密码错误")
		return nil, errs.ErrBadCredentials
	}
	if !security.CheckPassword(u.PasswordHash, req.Password) {
		_, _ = s.app.Cache.Incr(ctx, failKey, sec.LoginLockTime)
		s.loginLog(ctx, u.ID, req.Username, ip, ua, false, "账号或密码错误")
		return nil, errs.ErrBadCredentials
	}
	if u.Status != model.StatusEnabled {
		s.loginLog(ctx, u.ID, req.Username, ip, ua, false, "账号已停用")
		return nil, errs.ErrUserDisabled
	}
	_ = s.app.Cache.Del(ctx, failKey)

	return s.CompleteLogin(ctx, t.ID, &u, ip, ua, "登录成功")
}

// CompleteLogin 校验 MFA 并完成会话签发、并发会话限制、密码过期/强制 MFA 标记与登录日志记录（供密码登录与三方 OAuth 登录复用）。
func (s *Service) CompleteLogin(ctx context.Context, tid types.ID, u *model.User, ip, ua, successMsg string) (*session.TokenPair, error) {
	if s.app.Features.Enabled("mfa") {
		if mfaTok, required, mfaErr := s.issueMFAChallengeIfEnabled(ctx, tid, u.ID, ip, ua); mfaErr != nil {
			return nil, mfaErr
		} else if required {
			return &session.TokenPair{
				TokenType:   "Bearer",
				MFARequired: true,
				MFAToken:    mfaTok,
			}, nil
		}
	}

	now := time.Now().UTC()
	_ = db.From(ctx).Model(&model.User{}).Where("id = ?", u.ID).
		Updates(map[string]any{"last_login_at": now, "last_login_ip": ip}).Error

	tokens, err := s.app.Session.Create(ctx, u, ip, ua)
	if err != nil {
		return nil, err
	}
	if maxConc := s.app.Configs.Int(ctx, "security.session.maxConcurrent", 0); maxConc > 0 {
		_ = s.app.Session.EnforceMaxConcurrent(ctx, u.ID, maxConc)
	}
	if ctxkit.IsImpersonated(ctx) {
		tokens.MustChangePwd = false
		tokens.MFASetupRequired = false
	} else {
		pol := s.app.Configs.PasswordPolicy(ctx)
		tokens.MustChangePwd = security.NeedsPasswordChange(u.MustChangePwd, u.PwdChangedAt, pol.MaxAgeDays, now)
		tokens.MFASetupRequired = s.app.Features.Enabled("mfa") && s.userRoleRequiresMFA(ctx, u.ID)
	}
	s.loginLog(ctx, u.ID, u.Username, ip, ua, true, successMsg)
	return tokens, nil
}

// VerifyPassword 验证当前登录用户密码（锁屏解锁/高危二次确认），不签发新会话；密码错误返回 40103。
func (s *Service) VerifyPassword(ctx context.Context, password string) error {
	id := ctxkit.IdentityFrom(ctx)
	sec := s.app.Cfg.Security
	failKey := "verifypwd:fail:" + id.TenantID.String() + ":" + id.UserID.String()
	failCount := 0
	if v, ok, _ := s.app.Cache.Get(ctx, failKey); ok {
		failCount = atoi(v)
	}
	if sec.LoginMaxFailures > 0 && failCount >= sec.LoginMaxFailures {
		return errs.ErrTooManyRequests.WithMsg("密码验证失败次数过多，请 %d 分钟后再试", int(sec.LoginLockTime.Minutes()))
	}

	var u model.User
	if err := db.From(ctx).Select("id", "password_hash", "status").First(&u, id.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.ErrSessionInvalid
		}
		return err
	}
	if u.Status != model.StatusEnabled {
		return errs.ErrUserDisabled
	}
	if !security.CheckPassword(u.PasswordHash, password) {
		_, _ = s.app.Cache.Incr(ctx, failKey, sec.LoginLockTime)
		return errs.ErrBadCredentials
	}
	_ = s.app.Cache.Del(ctx, failKey)
	return nil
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
	var mustChangePwd, mfaSetupRequired bool
	if !ctxkit.IsImpersonated(ctx) {
		pol := s.app.Configs.PasswordPolicy(ctx)
		mustChangePwd = security.NeedsPasswordChange(u.MustChangePwd, u.PwdChangedAt, pol.MaxAgeDays, time.Now().UTC())
		mfaSetupRequired = snap.MFASetupRequired(s.app.Features.Enabled("mfa"))
	}
	return &CurrentUser{
		User: UserProfile{
			ID: u.ID, Username: u.Username, Nickname: u.Nickname, Email: u.Email, Phone: u.Phone,
			Avatar: file.NewService(s.app).ResolveAvatarURL(ctx, u.Avatar), Gender: u.Gender, Locale: u.Locale, Timezone: u.Timezone, DeptID: u.DeptID, DeptName: deptName,
			MustChangePwd: mustChangePwd, MFASetupRequired: mfaSetupRequired,
		},
		Tenant:       TenantBrief{ID: t.ID, Code: t.Code, Name: t.Name, IsPlatform: s.app.Tenants.IsPlatform(t.ID)},
		Roles:        roles,
		Permissions:  perms,
		IsSuperAdmin: snap.SuperAdmin,
		Impersonated: ctxkit.IsImpersonated(ctx),
	}, nil
}

// Menus 当前用户可见菜单树（dir / menu / link），自动补齐上级目录并递归裁剪无子项的空目录。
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
			ID: p.ID, ParentID: p.ParentID, Type: p.Type, Title: p.Title, I18nKey: p.I18nKey, Path: p.Path, Icon: p.Icon,
			Sort: p.Sort, Visible: p.Visible, KeepAlive: p.KeepAlive, Children: []*MenuItem{},
		})
	}
	return tree.PruneEmptyDirs(
		tree.Build(items),
		func(n *MenuItem) bool { return n.Type == model.PermDir },
		func(n *MenuItem) []*MenuItem { return n.Children },
		func(n *MenuItem, c []*MenuItem) { n.Children = c },
	), nil
}

// UpdateProfile 修改个人资料。
func (s *Service) UpdateProfile(ctx context.Context, req *UpdateProfileRequest) error {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	phone := strings.TrimSpace(req.Phone)
	updates := map[string]any{
		"nickname": req.Nickname, "email": email, "phone": phone, "gender": req.Gender,
	}
	avatar := strings.TrimSpace(req.Avatar)
	if !strings.HasPrefix(avatar, "/api/v1/public/files/ticket/") && !strings.Contains(avatar, "X-Amz-Signature=") {
		if avatar != "" {
			u, err := url.Parse(avatar)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return errs.Validation(errs.FieldError{Field: "avatar", Message: "头像链接格式不正确，仅支持 http/https 地址"})
			}
		}
		updates["avatar"] = avatar
	}
	if req.Locale != nil {
		updates["locale"] = *req.Locale
	}
	if req.Timezone != nil {
		updates["timezone"] = *req.Timezone
	}
	uid := ctxkit.UserID(ctx)
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if err := user.CheckContactUniqueTx(tx, email, phone, uid); err != nil {
			return err
		}
		return tx.Model(&model.User{}).Where("id = ?", uid).Updates(updates).Error
	})
}

// UploadAvatar 上传本人头像（仅允许光栅图片），存储 file:<id> 并返回实时短时预览链接。
func (s *Service) UploadAvatar(ctx context.Context, filename string, r io.Reader) (*AvatarUploadResult, error) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	switch ext {
	case "jpg", "jpeg", "png", "gif", "webp":
	default:
		return nil, errs.Biz("仅支持 JPG/PNG/GIF/WebP 格式的头像图片")
	}
	fsvc := file.NewService(s.app)
	dto, err := fsvc.Upload(ctx, filename, r, "avatar")
	if err != nil {
		return nil, err
	}
	ref := "file:" + dto.ID.String()
	if err := db.From(ctx).Model(&model.User{}).Where("id = ?", ctxkit.UserID(ctx)).Update("avatar", ref).Error; err != nil {
		return nil, err
	}
	u, err := fsvc.GetDownloadURL(ctx, dto.ID, false)
	if err != nil {
		return &AvatarUploadResult{Avatar: ref}, nil
	}
	return &AvatarUploadResult{Avatar: u.URL}, nil
}

// ListMySessions 返回当前用户的全部有效会话。
func (s *Service) ListMySessions(ctx context.Context) ([]MySessionDTO, error) {
	id := ctxkit.IdentityFrom(ctx)
	var rows []model.UserSession
	if err := db.From(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", id.UserID, time.Now().UTC()).
		Order("last_active_at DESC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]MySessionDTO, len(rows))
	for i, r := range rows {
		out[i] = MySessionDTO{
			ID: r.ID, UserID: r.UserID, Username: r.Username, IP: r.IP, UserAgent: r.UserAgent,
			LastActiveAt: r.LastActiveAt, ExpiresAt: r.ExpiresAt, CreatedAt: r.CreatedAt, Current: r.ID == id.SessionID,
		}
	}
	return out, nil
}

// RevokeMySession 自助下线本人其他会话。
func (s *Service) RevokeMySession(ctx context.Context, sid types.ID) error {
	id := ctxkit.IdentityFrom(ctx)
	if sid == id.SessionID {
		return errs.Biz("不能下线当前会话，请使用退出登录")
	}
	var sess model.UserSession
	if err := db.From(ctx).Where("id = ? AND user_id = ? AND revoked_at IS NULL", sid, id.UserID).First(&sess).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("会话")
		}
		return err
	}
	return s.app.Session.Revoke(ctx, sid)
}

// ListMyLoginLogs 返回当前用户的登录记录分页列表（排除软删重名历史账号的失败日志）。
func (s *Service) ListMyLoginLogs(ctx context.Context, q *MyLoginLogQuery) ([]MyLoginLogDTO, int64, error) {
	id := ctxkit.IdentityFrom(ctx)
	var u model.User
	if err := db.From(ctx).Select("id", "created_at").First(&u, id.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, errs.ErrSessionInvalid
		}
		return nil, 0, err
	}
	tx := db.From(ctx).Model(&model.LoginLog{}).
		Where("user_id = ? OR (user_id = 0 AND username = ? AND created_at >= ?)", id.UserID, id.Username, u.CreatedAt)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.LoginLog
	if err := tx.Order("created_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]MyLoginLogDTO, len(rows))
	for i, r := range rows {
		out[i] = MyLoginLogDTO{
			ID: r.ID, Username: r.Username, IP: r.IP, UserAgent: r.UserAgent,
			Status: r.Status, Message: r.Message, CreatedAt: r.CreatedAt,
		}
	}
	return out, total, nil
}

// ChangePassword 修改密码，按密码策略校验，成功后其他会话下线。
func (s *Service) ChangePassword(ctx context.Context, req *ChangePasswordRequest) error {
	id := ctxkit.IdentityFrom(ctx)
	var u model.User
	if err := db.From(ctx).Select("id", "password_hash").First(&u, id.UserID).Error; err != nil {
		return err
	}
	if !security.CheckPassword(u.PasswordHash, req.OldPassword) {
		return errs.Validation(errs.FieldError{Field: "oldPassword", Message: "原密码不正确"})
	}
	pol := s.app.Configs.PasswordPolicy(ctx)
	if msg := security.ValidatePassword(req.NewPassword, pol); msg != "" {
		return errs.Validation(errs.FieldError{Field: "newPassword", Message: msg})
	}
	if pol.HistoryCount > 0 {
		if security.CheckPassword(u.PasswordHash, req.NewPassword) {
			return errs.Validation(errs.FieldError{Field: "newPassword", Message: fmt.Sprintf("新密码不能与最近 %d 次使用过的密码相同", pol.HistoryCount)})
		}
		var recent []model.UserPasswordHistory
		if err := db.From(ctx).Where("user_id = ?", u.ID).Order("created_at DESC, id DESC").Limit(pol.HistoryCount).Find(&recent).Error; err != nil {
			return err
		}
		for _, h := range recent {
			if security.CheckPassword(h.PasswordHash, req.NewPassword) {
				return errs.Validation(errs.FieldError{Field: "newPassword", Message: fmt.Sprintf("新密码不能与最近 %d 次使用过的密码相同", pol.HistoryCount)})
			}
		}
	}
	hash, err := security.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", u.ID).Updates(map[string]any{
			"password_hash":   hash,
			"pwd_changed_at":  now,
			"must_change_pwd": false,
		}).Error; err != nil {
			return err
		}
		return tx.Create(&model.UserPasswordHistory{
			ID:           idgen.Next(),
			UserID:       u.ID,
			PasswordHash: hash,
			CreatedAt:    now,
		}).Error
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return s.app.Session.RevokeUser(ctx, u.ID, id.SessionID)
}

func (s *Service) loginLog(ctx context.Context, uid types.ID, username, ip, ua string, ok bool, msg string) {
	status := model.StatusEnabled
	if !ok {
		status = model.StatusDisabled
	}
	log := &model.LoginLog{
		ID: idgen.Next(), UserID: uid, Username: username, IP: ip, UserAgent: strx.TruncateUTF8(ua, 500),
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
