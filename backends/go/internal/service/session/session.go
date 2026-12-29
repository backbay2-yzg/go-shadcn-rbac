package session

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/types"
)

// TokenPair 登录 / 刷新返回的令牌。
type TokenPair struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	TokenType    string `json:"tokenType"`
	ExpiresIn    int    `json:"expiresIn"`
}

// Service 会话管理：每次登录创建一个会话，刷新令牌轮换，支持吊销与强制下线。
type Service struct {
	cache      cache.Cache
	jwt        *security.JWT
	refreshTTL time.Duration
}

func New(c cache.Cache, j *security.JWT, refreshTTL time.Duration) *Service {
	return &Service{cache: c, jwt: j, refreshTTL: refreshTTL}
}

func revokedKey(sid types.ID) string { return "sess:revoked:" + sid.String() }
func activeKey(sid types.ID) string  { return "sess:active:" + sid.String() }

// Create 创建会话并签发令牌（ctx 中必须已设置租户）。
func (s *Service) Create(ctx context.Context, u *model.User, ip, ua string) (*TokenPair, error) {
	refresh, err := security.RandomToken(32)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	sess := &model.UserSession{
		ID:               idgen.Next(),
		UserID:           u.ID,
		Username:         u.Username,
		RefreshTokenHash: security.SHA256Hex(refresh),
		IP:               ip,
		UserAgent:        truncate(ua, 500),
		ExpiresAt:        now.Add(s.refreshTTL),
		LastActiveAt:     now,
		CreatedAt:        now,
	}
	if err := db.From(ctx).Create(sess).Error; err != nil {
		return nil, err
	}
	return s.issue(sess, ctxkit.MustTenantID(ctx), refresh)
}

func (s *Service) issue(sess *model.UserSession, tid types.ID, refresh string) (*TokenPair, error) {
	access, err := s.jwt.Sign(security.Claims{TenantID: tid, UserID: sess.UserID, SessionID: sess.ID, Username: sess.Username})
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.jwt.TTL().Seconds()),
	}, nil
}

// Refresh 用刷新令牌换取新令牌（旧刷新令牌立即失效）。
// check 用于校验用户与租户当前是否仍然可用。
func (s *Service) Refresh(ctx context.Context, refresh string, check func(ctx context.Context, sess *model.UserSession) error) (*TokenPair, error) {
	var sess model.UserSession
	// 刷新时尚无租户上下文，按令牌摘要全局查找（摘要唯一）
	err := db.From(ctxkit.SkipTenant(ctx)).Where("refresh_token_hash = ?", security.SHA256Hex(refresh)).First(&sess).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrSessionInvalid
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if sess.RevokedAt != nil || now.After(sess.ExpiresAt) {
		return nil, errs.ErrSessionInvalid
	}
	tctx := ctxkit.WithTenant(ctx, sess.TenantID)
	if err := check(tctx, &sess); err != nil {
		return nil, err
	}
	next, err := security.RandomToken(32)
	if err != nil {
		return nil, err
	}
	// 条件更新保证并发刷新时只有一个成功
	res := db.From(tctx).Model(&model.UserSession{}).
		Where("id = ? AND refresh_token_hash = ?", sess.ID, sess.RefreshTokenHash).
		Updates(map[string]any{"refresh_token_hash": security.SHA256Hex(next), "last_active_at": now})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, errs.ErrSessionInvalid
	}
	return s.issue(&sess, sess.TenantID, next)
}

// Revoke 吊销会话（ctx 中必须已设置租户）。
func (s *Service) Revoke(ctx context.Context, sid types.ID) error {
	now := time.Now().UTC()
	if err := db.From(ctx).Model(&model.UserSession{}).Where("id = ? AND revoked_at IS NULL", sid).
		Update("revoked_at", now).Error; err != nil {
		return err
	}
	return s.markRevoked(ctx, sid)
}

// RevokeUser 吊销用户的全部会话，exceptSID 不为 0 时保留该会话。
func (s *Service) RevokeUser(ctx context.Context, uid, exceptSID types.ID) error {
	var ids []types.ID
	q := db.From(ctx).Model(&model.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", uid)
	if exceptSID != 0 {
		q = q.Where("id <> ?", exceptSID)
	}
	if err := q.Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.Revoke(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) markRevoked(ctx context.Context, sid types.ID) error {
	// 访问令牌有效期内都需要能识别出已吊销
	return s.cache.Set(ctx, revokedKey(sid), "1", s.jwt.TTL()+time.Minute)
}

// IsRevoked 会话是否已被吊销（基于缓存，供每个请求快速判断）。
func (s *Service) IsRevoked(ctx context.Context, sid types.ID) bool {
	_, ok, _ := s.cache.Get(ctx, revokedKey(sid))
	return ok
}

// Touch 更新会话最近活跃时间（每分钟最多一次）。
func (s *Service) Touch(ctx context.Context, sid types.ID) {
	if _, ok, _ := s.cache.Get(ctx, activeKey(sid)); ok {
		return
	}
	_ = s.cache.Set(ctx, activeKey(sid), "1", time.Minute)
	db.From(ctx).Model(&model.UserSession{}).Where("id = ?", sid).Update("last_active_at", time.Now().UTC())
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
