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
	"rbac/server/internal/pkg/strx"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/sse"
)

// TokenPair 登录 / 刷新返回的令牌。
type TokenPair struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	TokenType        string `json:"tokenType"`
	ExpiresIn        int    `json:"expiresIn"`
	MustChangePwd    bool   `json:"mustChangePwd"`
	MFASetupRequired bool   `json:"mfaSetupRequired,omitempty"`
	MFARequired      bool   `json:"mfaRequired,omitempty"`
	MFAToken         string `json:"mfaToken,omitempty"`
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

// Create 创建常规会话并签发令牌（ctx 中必须已设置租户）。
func (s *Service) Create(ctx context.Context, u *model.User, ip, ua string) (*TokenPair, error) {
	return s.create(ctx, u, ip, ua, false)
}

// CreateImpersonated 创建平台管理员模拟视角会话（持久化 impersonated=true 并透传至 JWT Claim）。
func (s *Service) CreateImpersonated(ctx context.Context, u *model.User, ip, ua string) (*TokenPair, error) {
	return s.create(ctx, u, ip, ua, true)
}

func (s *Service) create(ctx context.Context, u *model.User, ip, ua string, impersonated bool) (*TokenPair, error) {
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
		UserAgent:        strx.TruncateUTF8(ua, 500),
		Impersonated:     impersonated,
		ExpiresAt:        now.Add(s.refreshTTL),
		LastActiveAt:     now,
		CreatedAt:        now,
	}
	if err := db.From(ctx).Create(sess).Error; err != nil {
		return nil, err
	}
	_ = s.cache.Set(ctx, revokedKey(sess.ID), "0", s.activeRevokeCacheTTL(sess.ExpiresAt))
	return s.issue(sess, ctxkit.MustTenantID(ctx), refresh)
}

func (s *Service) activeRevokeCacheTTL(expiresAt time.Time) time.Duration {
	ttl := s.jwt.TTL() + time.Minute
	if rem := time.Until(expiresAt); rem > 0 && rem < ttl {
		ttl = rem
	}
	if ttl <= 0 {
		ttl = time.Second
	}
	return ttl
}

func (s *Service) issue(sess *model.UserSession, tid types.ID, refresh string) (*TokenPair, error) {
	access, err := s.jwt.Sign(security.Claims{
		TenantID:     tid,
		UserID:       sess.UserID,
		SessionID:    sess.ID,
		Username:     sess.Username,
		Impersonated: sess.Impersonated,
	})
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

// Refresh 用刷新令牌换取新令牌（旧刷新令牌立即失效，持久透传 sess.Impersonated 并预热双态吊销缓存）。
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
	// 条件更新保证并发刷新时只有一个成功，且并发吊销时不会续签
	res := db.From(tctx).Model(&model.UserSession{}).
		Where("id = ? AND refresh_token_hash = ? AND revoked_at IS NULL", sess.ID, sess.RefreshTokenHash).
		Updates(map[string]any{"refresh_token_hash": security.SHA256Hex(next), "last_active_at": now})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, errs.ErrSessionInvalid
	}
	_ = s.cache.Set(tctx, revokedKey(sess.ID), "0", s.activeRevokeCacheTTL(sess.ExpiresAt))
	return s.issue(&sess, sess.TenantID, next)
}

func (s *Service) revokeIDs(ctx context.Context, ids []types.ID) error {
	if len(ids) == 0 {
		return nil
	}
	now := time.Now().UTC()
	if err := db.From(ctx).Model(&model.UserSession{}).
		Where("id IN ? AND revoked_at IS NULL", ids).
		Update("revoked_at", now).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.markRevoked(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// Revoke 吊销会话（ctx 中必须已设置租户）。
func (s *Service) Revoke(ctx context.Context, sid types.ID) error {
	return s.revokeIDs(ctx, []types.ID{sid})
}

// RevokeUser 吊销用户的全部会话（单条批量 UPDATE + 写入吊销缓存），exceptSID 不为 0 时保留该会话。
func (s *Service) RevokeUser(ctx context.Context, uid, exceptSID types.ID) error {
	var ids []types.ID
	q := db.From(ctx).Model(&model.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", uid)
	if exceptSID != 0 {
		q = q.Where("id <> ?", exceptSID)
	}
	if err := q.Pluck("id", &ids).Error; err != nil {
		return err
	}
	return s.revokeIDs(ctx, ids)
}

// RevokeTenant 吊销指定租户下全部活跃会话并通知在线 SSE 客户端下线。
func (s *Service) RevokeTenant(ctx context.Context, tenantID types.ID, sseHub *sse.Hub) error {
	tctx := ctxkit.WithTenant(ctx, tenantID)
	var sids []types.ID
	if err := db.From(tctx).Model(&model.UserSession{}).
		Where("revoked_at IS NULL").
		Pluck("id", &sids).Error; err != nil {
		return err
	}
	if len(sids) == 0 {
		return nil
	}
	if err := s.revokeIDs(tctx, sids); err != nil {
		return err
	}
	if sseHub != nil {
		for _, sid := range sids {
			sseHub.PublishSession(tenantID, sid, sse.Event{
				Type:    "kick",
				Payload: map[string]any{"sessionId": sid},
			})
		}
	}
	return nil
}

// EnforceMaxConcurrent 保留用户最新的 maxConcurrent 个活跃会话，批量吊销更早的会话。
func (s *Service) EnforceMaxConcurrent(ctx context.Context, uid types.ID, maxConcurrent int) error {
	if maxConcurrent <= 0 {
		return nil
	}
	var ids []types.ID
	if err := db.From(ctx).Model(&model.UserSession{}).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", uid, time.Now().UTC()).
		Order("created_at DESC, id DESC").
		Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) <= maxConcurrent {
		return nil
	}
	return s.revokeIDs(ctx, ids[maxConcurrent:])
}

func (s *Service) markRevoked(ctx context.Context, sid types.ID) error {
	// 访问令牌有效期内都需要能识别出已吊销
	return s.cache.Set(ctx, revokedKey(sid), "1", s.jwt.TTL()+time.Minute)
}

// IsRevoked 会话是否已被吊销：优先读取双态缓存（"0"=有效 / "1"=已吊销）；
// 缓存未命中时回源数据库校验并回填缓存，防止内存重启或 Redis 驱逐后已吊销令牌复活。
func (s *Service) IsRevoked(ctx context.Context, sid types.ID) bool {
	if v, ok, err := s.cache.Get(ctx, revokedKey(sid)); err == nil && ok {
		return v == "1"
	}
	if !db.Ready() {
		return false
	}
	qctx := ctx
	if _, ok := ctxkit.TenantID(ctx); !ok {
		// Auth 中间件调用时尚未写入租户上下文，按全局唯一雪花 session ID 回源校验吊销状态
		qctx = ctxkit.SkipTenant(ctx)
	}
	var sess model.UserSession
	err := db.From(qctx).Select("revoked_at", "expires_at").First(&sess, sid).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			_ = s.markRevoked(ctx, sid)
		}
		return true
	}
	now := time.Now().UTC()
	if sess.RevokedAt != nil || now.After(sess.ExpiresAt) {
		_ = s.markRevoked(ctx, sid)
		return true
	}
	_ = s.cache.Set(ctx, revokedKey(sid), "0", s.activeRevokeCacheTTL(sess.ExpiresAt))
	return false
}

// Touch 更新会话最近活跃时间（通过原子 SetNX 保证每分钟最多写库一次）。
func (s *Service) Touch(ctx context.Context, sid types.ID) {
	if !db.Ready() {
		return
	}
	ok, err := s.cache.SetNX(ctx, activeKey(sid), "1", time.Minute)
	if err != nil || !ok {
		return
	}
	db.From(ctx).Model(&model.UserSession{}).Where("id = ?", sid).Update("last_active_at", time.Now().UTC())
}
