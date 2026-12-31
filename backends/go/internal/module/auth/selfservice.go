package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/module/notify"
	"rbac/server/internal/module/user"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/pkg/validate"
	"rbac/server/internal/service/session"
)

const (
	verifyCodeTTL        = 5 * time.Minute
	verifyCooldownTTL    = 60 * time.Second
	maxVerifyCodeRetries = 5
)

type SendVerifyCodeRequest struct {
	TenantCode string `json:"tenantCode" binding:"max=64"`
	Purpose    string `json:"purpose" binding:"required,oneof=register reset_password"`
	Channel    string `json:"channel" binding:"required,oneof=email sms"`
	Target     string `json:"target" binding:"required,min=3,max=191"`
}

type RegisterRequest struct {
	TenantCode string `json:"tenantCode" binding:"max=64"`
	Username   string `json:"username" binding:"required,min=2,max=64"`
	Password   string `json:"password" binding:"required,min=6,max=64"`
	Nickname   string `json:"nickname" binding:"max=64"`
	Email      string `json:"email" binding:"omitempty,email,max=128"`
	Phone      string `json:"phone" binding:"omitempty,phone,max=32"`
	VerifyCode string `json:"verifyCode" binding:"required,min=4,max=12"`
}

type ResetPasswordRequest struct {
	TenantCode  string `json:"tenantCode" binding:"max=64"`
	Target      string `json:"target" binding:"required,min=3,max=191"`
	VerifyCode  string `json:"verifyCode" binding:"required,min=4,max=12"`
	NewPassword string `json:"newPassword" binding:"required,min=6,max=64"`
}

func randomSixDigitCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func verifyCodeKey(tid, purpose, target string) string {
	return "auth:vcode:" + tid + ":" + purpose + ":" + strings.ToLower(strings.TrimSpace(target))
}

func verifyFailKey(tid, purpose, target string) string {
	return "auth:vcode:fail:" + tid + ":" + purpose + ":" + strings.ToLower(strings.TrimSpace(target))
}

func verifyCooldownKey(tid, purpose, target string) string {
	return "auth:vcode:cd:" + tid + ":" + purpose + ":" + strings.ToLower(strings.TrimSpace(target))
}

// PeekVerifyCodeForTest 仅供集成测试从缓存读取已生成的验证码（生产日志已脱敏）。
func PeekVerifyCodeForTest(ctx context.Context, c cache.Cache, tid types.ID, purpose, target string) (string, bool) {
	v, ok, _ := c.Get(ctx, verifyCodeKey(tid.String(), purpose, target))
	return v, ok
}

func (s *Service) checkVerifyCode(ctx context.Context, tid, purpose, target, input string) error {
	codeKey := verifyCodeKey(tid, purpose, target)
	failKey := verifyFailKey(tid, purpose, target)
	stored, ok, err := s.app.Cache.Get(ctx, codeKey)
	if err != nil {
		return err
	}
	if !ok {
		return errs.Validation(errs.FieldError{Field: "verifyCode", Message: "验证码错误或已过期"})
	}
	candidate := strings.TrimSpace(input)
	if subtle.ConstantTimeCompare([]byte(stored), []byte(candidate)) != 1 {
		attempts, _ := s.app.Cache.Incr(ctx, failKey, verifyCodeTTL)
		if attempts >= maxVerifyCodeRetries {
			_ = s.app.Cache.Del(ctx, codeKey, failKey)
			return errs.ErrTooManyRequests.WithMsg("验证码错误次数过多，请重新获取")
		}
		return errs.Validation(errs.FieldError{Field: "verifyCode", Message: "验证码错误或已过期"})
	}
	return nil
}

func (s *Service) consumeVerifyCode(ctx context.Context, tid, purpose, target, input string) error {
	codeKey := verifyCodeKey(tid, purpose, target)
	failKey := verifyFailKey(tid, purpose, target)
	stored, ok, err := s.app.Cache.GetDel(ctx, codeKey)
	if err != nil {
		return err
	}
	if !ok || subtle.ConstantTimeCompare([]byte(stored), []byte(strings.TrimSpace(input))) != 1 {
		return errs.Validation(errs.FieldError{Field: "verifyCode", Message: "验证码错误或已过期"})
	}
	_ = s.app.Cache.Del(ctx, failKey)
	return nil
}

func (s *Service) SendVerifyCode(ctx context.Context, req *SendVerifyCodeRequest) error {
	t, err := s.app.Tenants.ResolveForLogin(ctx, req.TenantCode)
	if err != nil {
		return err
	}
	ctx = ctxkit.WithTenant(ctx, t.ID)
	if s.app.Tenants.Enabled() && !t.Active(time.Now()) {
		return errs.ErrTenantDisabled
	}

	target := strings.TrimSpace(req.Target)
	switch req.Channel {
	case "email":
		target = strings.ToLower(target)
		if len(target) > 128 {
			return errs.Validation(errs.FieldError{Field: "target", Message: "邮箱长度不能超过 128 位"})
		}
		if addr, err := mail.ParseAddress(target); err != nil || addr.Address != target {
			return errs.Validation(errs.FieldError{Field: "target", Message: "邮箱格式不正确"})
		}
	case "sms":
		if !validate.IsValidPhone(target) {
			return errs.Validation(errs.FieldError{Field: "target", Message: "联系电话格式不正确"})
		}
	}

	if req.Purpose == "register" {
		if !s.app.Configs.Bool(ctx, "security.register.enabled", false) {
			return errs.Biz("当前未开放用户自助注册")
		}
		if req.Channel == "email" {
			if err := user.CheckContactUnique(ctx, target, "", 0); err != nil {
				return err
			}
		} else {
			if err := user.CheckContactUnique(ctx, "", target, 0); err != nil {
				return err
			}
		}
	}

	// 先抢占冷却键再查询账号是否存在，消除找回密码时的 429 账号枚举侧信道
	tidStr := t.ID.String()
	cdKey := verifyCooldownKey(tidStr, req.Purpose, target)
	if ok, _ := s.app.Cache.SetNX(ctx, cdKey, "1", verifyCooldownTTL); !ok {
		return errs.ErrTooManyRequests.WithMsg("验证码发送过于频繁，请 60 秒后再试")
	}

	if req.Purpose == "reset_password" {
		var cnt int64
		if err := db.From(ctx).Model(&model.User{}).
			Where("email = ? OR phone = ?", target, target).Count(&cnt).Error; err != nil {
			_ = s.app.Cache.Del(ctx, cdKey)
			return err
		}
		if cnt == 0 {
			return nil
		}
	}

	code, err := randomSixDigitCode()
	if err != nil {
		_ = s.app.Cache.Del(ctx, cdKey)
		return err
	}
	codeKey := verifyCodeKey(tidStr, req.Purpose, target)
	failKey := verifyFailKey(tidStr, req.Purpose, target)
	if err := s.app.Cache.Set(ctx, codeKey, code, verifyCodeTTL); err != nil {
		_ = s.app.Cache.Del(ctx, cdKey)
		return err
	}
	_ = s.app.Cache.Del(ctx, failKey)

	tplCode := "auth_verify_email"
	if req.Channel == "sms" {
		tplCode = "auth_verify_sms"
	}
	_, err = notify.NewService(s.app).SendTemplate(ctx, &notify.SendRequest{
		TemplateCode:  tplCode,
		Locale:        ctxkit.Locale(ctx),
		Recipient:     target,
		Vars:          map[string]string{"code": code, "minutes": "5"},
		SensitiveKeys: []string{"code"},
	})
	if err != nil {
		// 发送失败时回滚验证码与冷却键，避免用户被无故锁定 60 秒或残留未送达的验证码
		_ = s.app.Cache.Del(ctx, codeKey, cdKey)
		return err
	}
	return nil
}

// ResolveDefaultRegisterRole 仅按显式配置的 security.register.defaultRole 查找默认非内置非管理员角色，未配置时不分配角色。
func (s *Service) ResolveDefaultRegisterRole(ctx context.Context) (types.ID, bool) {
	code := strings.TrimSpace(s.app.Configs.String(ctx, "security.register.defaultRole", ""))
	if code == "" || code == model.RoleSuperAdmin || code == model.RoleTenantAdmin {
		return 0, false
	}
	var role model.Role
	err := db.From(ctx).
		Where("code = ? AND status = ? AND builtin = ?", code, model.StatusEnabled, false).
		First(&role).Error
	if err != nil {
		return 0, false
	}
	return role.ID, true
}

func (s *Service) Register(ctx context.Context, req *RegisterRequest, ip, ua string) (*session.TokenPair, error) {
	t, err := s.app.Tenants.ResolveForLogin(ctx, req.TenantCode)
	if err != nil {
		return nil, err
	}
	ctx = ctxkit.WithTenant(ctx, t.ID)
	if s.app.Tenants.Enabled() && !t.Active(time.Now()) {
		return nil, errs.ErrTenantDisabled
	}
	if !s.app.Configs.Bool(ctx, "security.register.enabled", false) {
		return nil, errs.Biz("当前未开放用户自助注册")
	}

	username := strings.TrimSpace(req.Username)
	if len([]rune(username)) < 2 {
		return nil, errs.Validation(errs.FieldError{Field: "username", Message: "用户名长度不能少于 2 位"})
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	phone := strings.TrimSpace(req.Phone)
	if email != "" && phone != "" {
		return nil, errs.Validation(errs.FieldError{Field: "email", Message: "请仅填写邮箱或手机号其中一项"})
	}
	target := email
	if target == "" {
		target = phone
	}
	if target == "" {
		return nil, errs.Validation(errs.FieldError{Field: "email", Message: "请填写邮箱或手机号用于接收验证码"})
	}
	if err := s.checkVerifyCode(ctx, t.ID.String(), "register", target, req.VerifyCode); err != nil {
		return nil, err
	}

	var dup int64
	if err := db.From(ctx).Model(&model.User{}).Where("username = ?", username).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, errs.Conflict("用户名 %s 已存在", username)
	}
	if err := user.CheckContactUnique(ctx, email, phone, 0); err != nil {
		return nil, err
	}
	if msg := security.ValidatePassword(req.Password, s.app.Configs.PasswordPolicy(ctx)); msg != "" {
		return nil, errs.Validation(errs.FieldError{Field: "password", Message: msg})
	}
	// 在事务行锁前计算 bcrypt 哈希
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	// 所有校验通过后原子消费验证码，避免并发重放
	if err := s.consumeVerifyCode(ctx, t.ID.String(), "register", target, req.VerifyCode); err != nil {
		return nil, err
	}

	// 默认根部门与显式配置的非管理员角色
	var dept model.Dept
	_ = db.From(ctx).Where("status = ?", model.StatusEnabled).Order("parent_id, sort, id").First(&dept).Error
	defaultRoleID, hasRole := s.ResolveDefaultRegisterRole(ctx)

	nickname := strings.TrimSpace(req.Nickname)
	if nickname == "" {
		nickname = username
	}
	now := time.Now().UTC()
	u := &model.User{
		DeptID:       dept.ID,
		Username:     username,
		PasswordHash: hash,
		Nickname:     nickname,
		Email:        email,
		Phone:        phone,
		Status:       model.StatusEnabled,
		PwdChangedAt: &now,
		LastLoginAt:  &now,
		LastLoginIP:  ip,
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := s.app.Tenants.CheckAndLockUserQuotaTx(ctx, tx, t.ID); err != nil {
			return err
		}
		if err := user.CheckContactUniqueTx(tx, email, phone, 0); err != nil {
			return err
		}
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.UserPasswordHistory{
			ID: idgen.Next(), UserID: u.ID, PasswordHash: hash, CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		if hasRole {
			if err := tx.Create(&model.UserRole{UserID: u.ID, RoleID: defaultRoleID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.app.Perm.BumpCurrent(ctx)

	tokens, err := s.app.Session.Create(ctx, u, ip, ua)
	if err != nil {
		return nil, err
	}
	tokens.MFASetupRequired = s.app.Features.Enabled("mfa") && s.userRoleRequiresMFA(ctx, u.ID)
	s.loginLog(ctx, u.ID, u.Username, ip, ua, true, "自助注册并登录")
	return tokens, nil
}

func (s *Service) ResetPassword(ctx context.Context, req *ResetPasswordRequest) error {
	t, err := s.app.Tenants.ResolveForLogin(ctx, req.TenantCode)
	if err != nil {
		return err
	}
	ctx = ctxkit.WithTenant(ctx, t.ID)
	if s.app.Tenants.Enabled() && !t.Active(time.Now()) {
		return errs.ErrTenantDisabled
	}

	target := strings.TrimSpace(req.Target)
	if strings.Contains(target, "@") {
		target = strings.ToLower(target)
	}
	if err := s.checkVerifyCode(ctx, t.ID.String(), "reset_password", target, req.VerifyCode); err != nil {
		return err
	}

	var users []model.User
	if err := db.From(ctx).Where("email = ? OR phone = ?", target, target).Limit(2).Find(&users).Error; err != nil {
		return err
	}
	if len(users) == 0 {
		return errs.NotFound("账号")
	}
	if len(users) > 1 {
		return errs.Biz("操作失败")
	}
	u := users[0]
	if u.Status != model.StatusEnabled {
		return errs.ErrUserDisabled
	}
	pol := s.app.Configs.PasswordPolicy(ctx)
	if msg := security.ValidatePassword(req.NewPassword, pol); msg != "" {
		return errs.Validation(errs.FieldError{Field: "newPassword", Message: msg})
	}
	if pol.HistoryCount > 0 {
		if security.CheckPassword(u.PasswordHash, req.NewPassword) {
			return errs.Validation(errs.FieldError{
				Field:   "newPassword",
				Message: fmt.Sprintf("新密码不能与最近 %d 次使用过的密码重复", pol.HistoryCount),
			})
		}
		var hist []model.UserPasswordHistory
		if err := db.From(ctx).Where("user_id = ?", u.ID).Order("created_at DESC, id DESC").Limit(pol.HistoryCount).Find(&hist).Error; err != nil {
			return err
		}
		for _, h := range hist {
			if security.CheckPassword(h.PasswordHash, req.NewPassword) {
				return errs.Validation(errs.FieldError{
					Field:   "newPassword",
					Message: fmt.Sprintf("新密码不能与最近 %d 次使用过的密码重复", pol.HistoryCount),
				})
			}
		}
	}
	hash, err := security.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	// 所有校验通过后原子消费验证码，避免并发重放
	if err := s.consumeVerifyCode(ctx, t.ID.String(), "reset_password", target, req.VerifyCode); err != nil {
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
			ID: idgen.Next(), UserID: u.ID, PasswordHash: hash, CreatedAt: now,
		}).Error
	})
	if err != nil {
		return err
	}
	_ = s.app.Cache.Del(ctx, LoginFailKey(t.ID, u.Username))
	s.app.Perm.BumpCurrent(ctx)
	return s.app.Session.RevokeUser(ctx, u.ID, 0)
}

// ---------------- Handler ----------------

func (h *Handler) SendVerifyCode(c *gin.Context) {
	req, ok := httpx.JSON[SendVerifyCodeRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.SendVerifyCode(c.Request.Context(), req))
}

func (h *Handler) Register(c *gin.Context) {
	req, ok := httpx.JSON[RegisterRequest](c)
	if !ok {
		return
	}
	tokens, err := h.svc.Register(c.Request.Context(), req, c.ClientIP(), c.Request.UserAgent())
	httpx.Data(c, tokens, err)
}

func (h *Handler) ResetPassword(c *gin.Context) {
	req, ok := httpx.JSON[ResetPasswordRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.ResetPassword(c.Request.Context(), req))
}
