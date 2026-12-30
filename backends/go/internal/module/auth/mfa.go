package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/totp"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
	"rbac/server/internal/service/session"
)

const (
	maxMFAVerifyAttempts = 5
	mfaChallengeTTL      = 5 * time.Minute
	mfaStepReplayTTL     = 2 * time.Minute
)

type MFAStatusDTO struct {
	Enabled                bool `json:"enabled"`
	RequiredByRole         bool `json:"requiredByRole"`
	RecoveryCodesRemaining int  `json:"recoveryCodesRemaining"`
}

type MFASetupResultDTO struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauthUri"`
}

type MFACodeRequest struct {
	Code string `json:"code" binding:"required,min=6,max=32"`
}

type MFAVerifyLoginRequest struct {
	MFAToken string `json:"mfaToken" binding:"required,max=256"`
	Code     string `json:"code" binding:"required,min=6,max=32"`
}

type MFAEnableResultDTO struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

type mfaLoginChallenge struct {
	TenantID types.ID `json:"tenantId"`
	UserID   types.ID `json:"userId"`
	IP       string   `json:"ip"`
	UA       string   `json:"ua"`
}

func (s *Service) mfaSecretKey() string {
	return s.app.Cfg.EffectiveEncryptionKey()
}

func (s *Service) mfaUserLockTTL() time.Duration {
	if s.app != nil && s.app.Cfg != nil && s.app.Cfg.Security.LoginLockTime > 0 {
		return s.app.Cfg.Security.LoginLockTime
	}
	return 15 * time.Minute
}

func mfaLoginKey(tok string) string     { return "mfa:login:" + security.SHA256Hex(tok) }
func mfaLoginFailKey(tok string) string { return "mfa:login:fail:" + security.SHA256Hex(tok) }
func mfaSetupKey(tid, uid types.ID) string {
	return "mfa:setup:" + tid.String() + ":" + uid.String()
}
func mfaUserFailKey(tid, uid types.ID) string {
	return "mfa:user:fail:" + tid.String() + ":" + uid.String()
}
func mfaStepKey(tid, uid types.ID, step int64) string {
	return "mfa:step:" + tid.String() + ":" + uid.String() + ":" + strconv.FormatInt(step, 10)
}

func (s *Service) isUserMFALocked(ctx context.Context, tid, uid types.ID) bool {
	if v, ok, _ := s.app.Cache.Get(ctx, mfaUserFailKey(tid, uid)); ok && atoi(v) >= maxMFAVerifyAttempts {
		return true
	}
	return false
}

func (s *Service) recordUserMFAFail(ctx context.Context, tid, uid types.ID) int64 {
	n, _ := s.app.Cache.Incr(ctx, mfaUserFailKey(tid, uid), s.mfaUserLockTTL())
	return n
}

func (s *Service) clearUserMFAFail(ctx context.Context, tid, uid types.ID) {
	_ = s.app.Cache.Del(ctx, mfaUserFailKey(tid, uid))
}

func (s *Service) issueMFAChallengeIfEnabled(ctx context.Context, tid, uid types.ID, ip, ua string) (string, bool, error) {
	var rec model.UserMFA
	err := db.From(ctx).Where("user_id = ? AND enabled = ?", uid, true).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	tok, err := security.RandomToken(24)
	if err != nil {
		return "", false, err
	}
	raw, _ := json.Marshal(mfaLoginChallenge{TenantID: tid, UserID: uid, IP: ip, UA: ua})
	if err := s.app.Cache.Set(ctx, mfaLoginKey(tok), string(raw), mfaChallengeTTL); err != nil {
		return "", false, err
	}
	return tok, true, nil
}

func (s *Service) userRoleRequiresMFA(ctx context.Context, uid types.ID) bool {
	var cnt int64
	_ = db.From(ctx).Model(&model.Role{}).
		Where("status = ? AND require_mfa = ? AND id IN (?)",
			model.StatusEnabled, true,
			db.From(ctx).Model(&model.UserRole{}).Select("role_id").Where("user_id = ?", uid),
		).Count(&cnt).Error
	return cnt > 0
}

func (s *Service) decodeRecoveryHashes(enc *string) []string {
	if enc == nil || *enc == "" {
		return nil
	}
	hashes, err := security.DecryptJSON[[]string](s.mfaSecretKey(), *enc)
	if err != nil {
		return nil
	}
	return hashes
}

func (s *Service) encodeRecoveryHashes(hashes []string) (*string, error) {
	enc, err := security.EncryptJSON(s.mfaSecretKey(), hashes)
	if err != nil {
		return nil, err
	}
	return &enc, nil
}

func (s *Service) checkAndRecordTOTPStep(ctx context.Context, tid, uid types.ID, step int64) bool {
	ok, err := s.app.Cache.SetNX(ctx, mfaStepKey(tid, uid, step), "1", mfaStepReplayTTL)
	return err == nil && ok
}

func (s *Service) verifyUserMFACode(ctx context.Context, tid types.ID, rec *model.UserMFA, code string) (bool, error) {
	if rec.SecretEnc == nil || *rec.SecretEnc == "" {
		return false, nil
	}
	key := s.mfaSecretKey()
	secret, err := security.DecryptString(key, *rec.SecretEnc)
	if err != nil {
		return false, err
	}
	if step, ok := totp.VerifyWithStep(secret, code, time.Now().UTC()); ok {
		if !s.checkAndRecordTOTPStep(ctx, tid, rec.UserID, step) {
			return false, nil
		}
		return true, nil
	}
	// 尝试在事务行锁内匹配并原子消耗一次性恢复码，防止并发重放
	var matched bool
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		var locked model.UserMFA
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND enabled = ?", rec.UserID, true).
			First(&locked).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		hashes := s.decodeRecoveryHashes(locked.RecoveryCodesJSON)
		for i, h := range hashes {
			if totp.VerifyRecoveryCode(code, h, key) {
				remaining := make([]string, 0, len(hashes)-1)
				remaining = append(remaining, hashes[:i]...)
				remaining = append(remaining, hashes[i+1:]...)
				enc, err := s.encodeRecoveryHashes(remaining)
				if err != nil {
					return err
				}
				if err := tx.Model(&model.UserMFA{}).
					Where("user_id = ?", locked.UserID).
					Updates(map[string]any{"recovery_codes_json": *enc, "updated_at": time.Now().UTC()}).Error; err != nil {
					return err
				}
				matched = true
				return nil
			}
		}
		return nil
	})
	return matched, err
}

func (s *Service) VerifyMFALogin(ctx context.Context, req *MFAVerifyLoginRequest, ip, ua string) (*session.TokenPair, error) {
	tok := strings.TrimSpace(req.MFAToken)
	key := mfaLoginKey(tok)
	failKey := mfaLoginFailKey(tok)
	raw, ok, err := s.app.Cache.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.ErrMFARequired.WithMsg("MFA 验证会话已过期，请重新登录")
	}
	var ch mfaLoginChallenge
	if err := json.Unmarshal([]byte(raw), &ch); err != nil {
		return nil, errs.ErrMFARequired
	}
	ctx = ctxkit.WithTenant(ctx, ch.TenantID)
	if err := s.app.Tenants.CheckActive(ctx, ch.TenantID); err != nil {
		_ = s.app.Cache.Del(ctx, key, failKey)
		return nil, err
	}
	if s.isUserMFALocked(ctx, ch.TenantID, ch.UserID) {
		_ = s.app.Cache.Del(ctx, key, failKey)
		return nil, errs.ErrTooManyRequests.WithMsg("MFA 验证失败次数过多，请稍后再试")
	}

	// 在消费一次性 TOTP/恢复码之前先校验用户状态，避免停用账号时无谓销毁恢复码
	var u model.User
	if err := db.From(ctx).First(&u, ch.UserID).Error; err != nil {
		_ = s.app.Cache.Del(ctx, key, failKey)
		return nil, errs.ErrUserDisabled
	}
	if u.Status != model.StatusEnabled {
		_ = s.app.Cache.Del(ctx, key, failKey)
		return nil, errs.ErrUserDisabled
	}

	var rec model.UserMFA
	if err := db.From(ctx).Where("user_id = ? AND enabled = ?", ch.UserID, true).First(&rec).Error; err != nil {
		return nil, errs.ErrMFARequired
	}
	valid, err := s.verifyUserMFACode(ctx, ch.TenantID, &rec, req.Code)
	if err != nil {
		return nil, err
	}
	if !valid {
		attempts, _ := s.app.Cache.Incr(ctx, failKey, mfaChallengeTTL)
		userAttempts := s.recordUserMFAFail(ctx, ch.TenantID, ch.UserID)
		if attempts >= maxMFAVerifyAttempts || userAttempts >= maxMFAVerifyAttempts {
			_ = s.app.Cache.Del(ctx, key, failKey)
			return nil, errs.ErrTooManyRequests.WithMsg("MFA 验证失败次数过多，请重新登录")
		}
		return nil, errs.Validation(errs.FieldError{Field: "code", Message: "动态验证码或恢复码无效"})
	}
	// 原子消费一次性挑战令牌，防止并发重放签发多个会话
	if _, consumed, err := s.app.Cache.GetDel(ctx, key); err != nil {
		return nil, err
	} else if !consumed {
		return nil, errs.ErrMFARequired.WithMsg("MFA 验证会话已过期，请重新登录")
	}
	_ = s.app.Cache.Del(ctx, failKey)
	s.clearUserMFAFail(ctx, ch.TenantID, ch.UserID)

	clientIP := strings.TrimSpace(ip)
	if clientIP == "" {
		clientIP = ch.IP
	}
	clientUA := strings.TrimSpace(ua)
	if clientUA == "" {
		clientUA = ch.UA
	}

	now := time.Now().UTC()
	_ = db.From(ctx).Model(&model.User{}).Where("id = ?", u.ID).
		Updates(map[string]any{"last_login_at": now, "last_login_ip": clientIP}).Error

	tokens, err := s.app.Session.Create(ctx, &u, clientIP, clientUA)
	if err != nil {
		return nil, err
	}
	if maxConc := s.app.Configs.Int(ctx, "security.session.maxConcurrent", 0); maxConc > 0 {
		_ = s.app.Session.EnforceMaxConcurrent(ctx, u.ID, maxConc)
	}
	pol := s.app.Configs.PasswordPolicy(ctx)
	tokens.MustChangePwd = security.NeedsPasswordChange(u.MustChangePwd, u.PwdChangedAt, pol.MaxAgeDays, now)
	tokens.MFASetupRequired = false
	s.loginLog(ctx, u.ID, u.Username, clientIP, clientUA, true, "登录成功 (MFA)")
	return tokens, nil
}

func (s *Service) GetMyMFAStatus(ctx context.Context) (*MFAStatusDTO, error) {
	uid := ctxkit.UserID(ctx)
	out := &MFAStatusDTO{
		RequiredByRole: s.userRoleRequiresMFA(ctx, uid),
	}
	var rec model.UserMFA
	if err := db.From(ctx).Where("user_id = ?", uid).First(&rec).Error; err == nil {
		out.Enabled = rec.Enabled
		out.RecoveryCodesRemaining = len(s.decodeRecoveryHashes(rec.RecoveryCodesJSON))
	}
	return out, nil
}

func (s *Service) SetupMyMFA(ctx context.Context) (*MFASetupResultDTO, error) {
	if ctxkit.IsImpersonated(ctx) {
		return nil, errs.ErrForbidden.WithMsg("模拟会话不允许操作 MFA 设置")
	}
	id := ctxkit.IdentityFrom(ctx)
	var cnt int64
	if err := db.From(ctx).Model(&model.UserMFA{}).Where("user_id = ? AND enabled = ?", id.UserID, true).Count(&cnt).Error; err != nil {
		return nil, err
	}
	if cnt > 0 {
		return nil, errs.Biz("当前账号已启用 MFA，请先关闭后再重新绑定")
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		return nil, err
	}
	if err := s.app.Cache.Set(ctx, mfaSetupKey(id.TenantID, id.UserID), secret, 10*time.Minute); err != nil {
		return nil, err
	}
	issuer := s.app.Configs.String(ctx, "sys.app.name", "RBAC Admin")
	return &MFASetupResultDTO{
		Secret:     secret,
		OTPAuthURI: totp.OTPAuthURI(issuer, id.Username, secret),
	}, nil
}

func (s *Service) EnableMyMFA(ctx context.Context, req *MFACodeRequest) (*MFAEnableResultDTO, error) {
	if ctxkit.IsImpersonated(ctx) {
		return nil, errs.ErrForbidden.WithMsg("模拟会话不允许操作 MFA 设置")
	}
	id := ctxkit.IdentityFrom(ctx)
	setupKey := mfaSetupKey(id.TenantID, id.UserID)
	secret, ok, err := s.app.Cache.Get(ctx, setupKey)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.Biz("MFA 初始化已过期，请重新生成密钥")
	}
	if s.isUserMFALocked(ctx, id.TenantID, id.UserID) {
		return nil, errs.ErrTooManyRequests.WithMsg("MFA 验证失败次数过多，请稍后再试")
	}
	step, valid := totp.VerifyWithStep(secret, req.Code, time.Now().UTC())
	if !valid {
		if s.recordUserMFAFail(ctx, id.TenantID, id.UserID) >= maxMFAVerifyAttempts {
			return nil, errs.ErrTooManyRequests.WithMsg("MFA 验证失败次数过多，请稍后再试")
		}
		return nil, errs.Validation(errs.FieldError{Field: "code", Message: "6 位动态验证码不正确"})
	}

	key := s.mfaSecretKey()
	secEnc, err := security.EncryptString(key, secret)
	if err != nil {
		return nil, err
	}
	plainCodes, hashes := totp.GenerateRecoveryCodesWithKey(8, key)
	codesEnc, err := s.encodeRecoveryHashes(hashes)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		var existing model.UserMFA
		findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", id.UserID).First(&existing).Error
		if findErr == nil {
			if existing.Enabled {
				return errs.Biz("当前账号已启用 MFA，请先关闭后再重新绑定")
			}
			return tx.Model(&model.UserMFA{}).Where("user_id = ?", id.UserID).Updates(map[string]any{
				"secret_enc":          secEnc,
				"recovery_codes_json": *codesEnc,
				"enabled":             true,
				"updated_at":          now,
			}).Error
		}
		if !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		rec := &model.UserMFA{
			UserID:            id.UserID,
			SecretEnc:         &secEnc,
			RecoveryCodesJSON: codesEnc,
			Enabled:           true,
			CreatedAt:         now,
			UpdatedAt:         now,
		}
		return tx.Create(rec).Error
	})
	if err != nil {
		return nil, err
	}
	_ = s.app.Cache.Set(ctx, mfaStepKey(id.TenantID, id.UserID, step), "1", mfaStepReplayTTL)
	_ = s.app.Cache.Del(ctx, setupKey)
	s.clearUserMFAFail(ctx, id.TenantID, id.UserID)
	s.app.Perm.BumpCurrent(ctx)
	return &MFAEnableResultDTO{RecoveryCodes: plainCodes}, nil
}

func (s *Service) DisableMyMFA(ctx context.Context, req *MFACodeRequest) error {
	if ctxkit.IsImpersonated(ctx) {
		return errs.ErrForbidden.WithMsg("模拟会话不允许操作 MFA 设置")
	}
	id := ctxkit.IdentityFrom(ctx)
	if s.userRoleRequiresMFA(ctx, id.UserID) {
		return errs.Biz("当前角色已强制要求开启 MFA，无法自行关闭")
	}
	var rec model.UserMFA
	if err := db.From(ctx).Where("user_id = ? AND enabled = ?", id.UserID, true).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.Biz("当前账号未启用 MFA")
		}
		return err
	}
	if s.isUserMFALocked(ctx, id.TenantID, id.UserID) {
		return errs.ErrTooManyRequests.WithMsg("MFA 验证失败次数过多，请稍后再试")
	}
	valid, err := s.verifyUserMFACode(ctx, id.TenantID, &rec, req.Code)
	if err != nil {
		return err
	}
	if !valid {
		if s.recordUserMFAFail(ctx, id.TenantID, id.UserID) >= maxMFAVerifyAttempts {
			return errs.ErrTooManyRequests.WithMsg("MFA 验证失败次数过多，请稍后再试")
		}
		return errs.Validation(errs.FieldError{Field: "code", Message: "动态验证码或恢复码无效"})
	}
	if err := db.From(ctx).Where("user_id = ?", id.UserID).Delete(&model.UserMFA{}).Error; err != nil {
		return err
	}
	_ = s.app.Cache.Del(ctx, mfaSetupKey(id.TenantID, id.UserID))
	s.clearUserMFAFail(ctx, id.TenantID, id.UserID)
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) ResetUserMFA(ctx context.Context, targetUserID types.ID) error {
	if targetUserID == ctxkit.UserID(ctx) {
		return errs.Biz("不能重置自己的 MFA")
	}
	var u model.User
	if err := db.From(ctx).Model(&model.User{}).
		Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id")).
		Where("sys_user.id = ?", targetUserID).
		First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("用户")
		}
		return err
	}
	if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
		return err
	}
	if err := db.From(ctx).Where("user_id = ?", targetUserID).Delete(&model.UserMFA{}).Error; err != nil {
		return err
	}
	tid := ctxkit.MustTenantID(ctx)
	_ = s.app.Cache.Del(ctx, mfaSetupKey(tid, targetUserID))
	s.clearUserMFAFail(ctx, tid, targetUserID)
	s.app.Perm.BumpCurrent(ctx)
	return s.app.Session.RevokeUser(ctx, targetUserID, 0)
}

// ---------------- Handler ----------------

func (h *Handler) VerifyMFALogin(c *gin.Context) {
	req, ok := httpx.JSON[MFAVerifyLoginRequest](c)
	if !ok {
		return
	}
	out, err := h.svc.VerifyMFALogin(c.Request.Context(), req, c.ClientIP(), c.Request.UserAgent())
	httpx.Data(c, out, err)
}

func (h *Handler) GetMyMFAStatus(c *gin.Context) {
	out, err := h.svc.GetMyMFAStatus(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) SetupMyMFA(c *gin.Context) {
	out, err := h.svc.SetupMyMFA(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) EnableMyMFA(c *gin.Context) {
	req, ok := httpx.JSON[MFACodeRequest](c)
	if !ok {
		return
	}
	out, err := h.svc.EnableMyMFA(c.Request.Context(), req)
	httpx.Data(c, out, err)
}

func (h *Handler) DisableMyMFA(c *gin.Context) {
	req, ok := httpx.JSON[MFACodeRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DisableMyMFA(c.Request.Context(), req))
}

func (h *Handler) ResetUserMFA(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.ResetUserMFA(c.Request.Context(), id))
}
