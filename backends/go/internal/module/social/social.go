package social

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/module/auth"
	"rbac/server/internal/module/user"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	pkgoauth "rbac/server/internal/pkg/oauth"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/session"
)

type ProviderBriefDTO struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	Label string `json:"label"`
}

type AuthorizeResultDTO struct {
	AuthorizeURL string `json:"authorizeUrl"`
	State        string `json:"state"`
}

type CallbackRequest struct {
	Code  string `json:"code" binding:"required,max=1024"`
	State string `json:"state" binding:"required,max=256"`
}

type UserSocialDTO struct {
	ID        types.ID  `json:"id"`
	Provider  string    `json:"provider"`
	OpenID    string    `json:"openId"`
	Nickname  string    `json:"nickname"`
	Email     string    `json:"email"`
	Avatar    string    `json:"avatar"`
	CreatedAt time.Time `json:"createdAt"`
}

type oauthStatePayload struct {
	Provider    string   `json:"provider"`
	TenantCode  string   `json:"tenantCode"`
	TenantID    types.ID `json:"tenantId"`
	UserID      types.ID `json:"userId,omitempty"`
	Intent      string   `json:"intent"` // login | bind
	Verifier    string   `json:"verifier"`
	RedirectURI string   `json:"redirectUri"`
}

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) provider(key string) (pkgoauth.ProviderConfig, error) {
	if key == "" || s.app == nil || s.app.Cfg == nil {
		return pkgoauth.ProviderConfig{}, errs.NotFound("三方登录提供商")
	}
	cfg, ok := s.app.Cfg.OAuth[key]
	if !ok || !cfg.Enabled || cfg.ClientID == "" {
		return pkgoauth.ProviderConfig{}, errs.NotFound("三方登录提供商")
	}
	label := cfg.Label
	if label == "" {
		label = strings.ToUpper(key[:1]) + key[1:]
	}
	typ := cfg.Type
	if typ == "" {
		typ = "oidc"
	}
	return pkgoauth.ProviderConfig{
		Key:                  key,
		Type:                 typ,
		Label:                label,
		ClientID:             cfg.ClientID,
		ClientSecret:         cfg.ClientSecret,
		AuthURL:              cfg.AuthURL,
		TokenURL:             cfg.TokenURL,
		UserInfoURL:          cfg.UserInfoURL,
		Scopes:               cfg.Scopes,
		RedirectURL:          cfg.RedirectURL,
		AllowPrivateOutbound: s.app.Cfg.Security.AllowPrivateOutbound,
	}, nil
}

func (s *Service) ListProviders() []ProviderBriefDTO {
	out := []ProviderBriefDTO{}
	if s.app == nil || s.app.Cfg == nil {
		return out
	}
	keys := make([]string, 0, len(s.app.Cfg.OAuth))
	for k, v := range s.app.Cfg.OAuth {
		if k != "" && v.Enabled && v.ClientID != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		p, err := s.provider(k)
		if err != nil {
			continue
		}
		out = append(out, ProviderBriefDTO{Key: p.Key, Type: p.Type, Label: p.Label})
	}
	return out
}

func (s *Service) validateRedirectURI(p pkgoauth.ProviderConfig, redirectURI string) (string, error) {
	redirectURI = strings.TrimSpace(redirectURI)
	cfgRedirect := strings.TrimSpace(p.RedirectURL)
	if cfgRedirect != "" {
		if redirectURI != "" && redirectURI != cfgRedirect {
			return "", errs.Biz("redirectUri 与已配置的回调地址不匹配")
		}
		return cfgRedirect, nil
	}
	if redirectURI == "" {
		return "", nil
	}
	u, err := url.Parse(redirectURI)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", errs.Biz("redirectUri 格式不合法")
	}
	// 当服务端显式限制了 CORSOrigins（非 "*"）时，仅允许同源回调，防止开放重定向与授权码劫持
	origins := s.app.Cfg.Server.CORSOrigins
	if len(origins) > 0 {
		allowAll := false
		targetOrigin := strings.ToLower(u.Scheme + "://" + u.Host)
		matched := false
		for _, o := range origins {
			o = strings.TrimSpace(o)
			if o == "*" {
				allowAll = true
				break
			}
			if strings.ToLower(strings.TrimRight(o, "/")) == targetOrigin {
				matched = true
			}
		}
		if !allowAll && !matched {
			return "", errs.Biz("redirectUri 来源不在允许范围内")
		}
	}
	return redirectURI, nil
}

func oauthStateKey(state string) string {
	return "oauth:state:" + security.SHA256Hex(state)
}

func extractBearerToken(header string) (string, bool) {
	header = strings.TrimSpace(header)
	if len(header) < 7 || !strings.EqualFold(header[:7], "Bearer ") {
		return "", false
	}
	tok := strings.TrimSpace(header[7:])
	return tok, tok != ""
}

func isValidHTTPAvatar(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func sanitizeSocialProfile(ext *pkgoauth.ExternalUser) (email, avatar string) {
	if ext == nil {
		return "", ""
	}
	email = strings.ToLower(strings.TrimSpace(ext.Email))
	if av := strings.TrimSpace(ext.Avatar); av != "" && isValidHTTPAvatar(av) {
		avatar = av
	}
	return email, avatar
}

func (s *Service) Authorize(ctx context.Context, providerKey, tenantCode, redirectURI, authHeader string) (*AuthorizeResultDTO, error) {
	p, err := s.provider(providerKey)
	if err != nil {
		return nil, err
	}
	resolvedRedirect, err := s.validateRedirectURI(p, redirectURI)
	if err != nil {
		return nil, err
	}
	state := pkgoauth.RandomToken(24)
	verifier := pkgoauth.RandomToken(32)
	authURL, err := p.BuildAuthorizeURL(state, verifier, resolvedRedirect)
	if err != nil {
		return nil, errs.Biz("生成授权地址失败：%s", err.Error())
	}

	payloadObj := oauthStatePayload{
		Provider:    providerKey,
		TenantCode:  strings.TrimSpace(tenantCode),
		Intent:      "login",
		Verifier:    verifier,
		RedirectURI: resolvedRedirect,
	}
	if strings.TrimSpace(authHeader) != "" {
		tok, ok := extractBearerToken(authHeader)
		if !ok || s.app.JWT == nil {
			return nil, errs.ErrUnauthorized
		}
		claims, err := s.app.JWT.Parse(tok)
		if err != nil {
			if errors.Is(err, security.ErrTokenExpired) {
				return nil, errs.ErrTokenExpired
			}
			return nil, errs.ErrUnauthorized
		}
		if s.app.Session.IsRevoked(ctx, claims.SessionID) {
			return nil, errs.ErrSessionInvalid
		}
		if err := s.app.Tenants.CheckActive(ctx, claims.TenantID); err != nil {
			return nil, err
		}
		payloadObj.Intent = "bind"
		payloadObj.TenantID = claims.TenantID
		payloadObj.UserID = claims.UserID
	} else {
		if t, err := s.app.Tenants.ResolveForLogin(ctx, payloadObj.TenantCode); err == nil {
			payloadObj.TenantID = t.ID
		}
	}

	payload, _ := json.Marshal(payloadObj)
	if err := s.app.Cache.Set(ctx, oauthStateKey(state), string(payload), 10*time.Minute); err != nil {
		return nil, err
	}
	return &AuthorizeResultDTO{AuthorizeURL: authURL, State: state}, nil
}

func (s *Service) consumeState(ctx context.Context, providerKey, state string) (*oauthStatePayload, error) {
	raw, ok, err := s.app.Cache.GetDel(ctx, oauthStateKey(state))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.Biz("授权状态无效或已过期，请重新发起登录")
	}
	var st oauthStatePayload
	if err := json.Unmarshal([]byte(raw), &st); err != nil || st.Provider != providerKey {
		return nil, errs.Biz("授权状态不匹配")
	}
	return &st, nil
}

func (s *Service) userHasBuiltinRole(ctx context.Context, uid types.ID) (bool, error) {
	var cnt int64
	err := db.From(ctx).Model(&model.Role{}).
		Where("builtin = ? AND id IN (?)", true,
			db.From(ctx).Model(&model.UserRole{}).Select("role_id").Where("user_id = ?", uid),
		).Count(&cnt).Error
	return cnt > 0, err
}

func (s *Service) Callback(ctx context.Context, providerKey string, req *CallbackRequest, ip, ua string) (*session.TokenPair, error) {
	p, err := s.provider(providerKey)
	if err != nil {
		return nil, err
	}
	st, err := s.consumeState(ctx, providerKey, req.State)
	if err != nil {
		return nil, err
	}
	if st.Intent == "bind" {
		return nil, errs.Biz("授权状态仅用于账号绑定，请重新发起登录")
	}
	t, err := s.app.Tenants.ResolveForLogin(ctx, st.TenantCode)
	if err != nil {
		return nil, err
	}
	ctx = ctxkit.WithTenant(ctx, t.ID)
	if s.app.Tenants.Enabled() && !t.Active(time.Now()) {
		return nil, errs.ErrTenantDisabled
	}

	ext, err := p.ExchangeAndFetchUser(ctx, req.Code, st.Verifier, st.RedirectURI)
	if err != nil {
		return nil, errs.Biz("三方登录认证失败：%s", err.Error())
	}

	extEmail, extAvatar := sanitizeSocialProfile(ext)
	var u model.User
	var link model.UserSocial
	err = db.From(ctx).Where("provider = ? AND open_id = ?", providerKey, ext.OpenID).First(&link).Error
	if err == nil {
		if err := db.From(ctx).First(&u, link.UserID).Error; err != nil {
			return nil, errs.ErrUserDisabled
		}
	} else if errors.Is(err, gorm.ErrRecordNotFound) {
		// 1. 仅当外部 IdP 明确声明 email_verified=true 时，匹配租户内已有账号（不加 status=1 过滤，防止停用账号借自动建号绕过封禁）
		matched := false
		if extEmail != "" && ext.EmailVerified {
			var candidates []model.User
			if err := db.From(ctx).Where("email = ?", extEmail).Limit(2).Find(&candidates).Error; err != nil {
				return nil, err
			}
			if len(candidates) == 1 {
				if candidates[0].Status != model.StatusEnabled {
					return nil, errs.ErrUserDisabled
				}
				hasBuiltin, err := s.userHasBuiltinRole(ctx, candidates[0].ID)
				if err != nil {
					return nil, err
				}
				if hasBuiltin {
					// 内置管理员禁止邮箱自动绑定，也绝不回退到新建重复邮箱账号
					return nil, errs.Biz("该三方账号未绑定系统用户，请先登录后在个人中心绑定")
				}
				u = candidates[0]
				matched = true
			} else if len(candidates) > 1 {
				return nil, errs.Biz("该三方账号未绑定系统用户，请先登录后在个人中心绑定")
			}
		}
		if matched {
			newLink := &model.UserSocial{
				UserID:   u.ID,
				Provider: providerKey,
				OpenID:   ext.OpenID,
				UnionID:  ext.UnionID,
				Nickname: ext.Nickname,
				Email:    extEmail,
				Avatar:   extAvatar,
			}
			if err := db.From(ctx).Create(newLink).Error; err != nil {
				return nil, err
			}
		} else {
			// 2. 未匹配且开启自助注册时，在同一事务内原子创建账号与三方绑定
			if !s.app.Configs.Bool(ctx, "security.register.enabled", false) {
				return nil, errs.Biz("该三方账号未绑定系统用户，请先登录后在个人中心绑定")
			}
			created, err := s.provisionUserWithSocial(ctx, t, providerKey, ext, ip)
			if err != nil {
				return nil, err
			}
			u = *created
		}
	} else {
		return nil, err
	}

	if u.Status != model.StatusEnabled {
		return nil, errs.ErrUserDisabled
	}

	// 复用 auth.CompleteLogin，确保 MFA 二次验证、并发会话上限、密码过期标记与登录日志一致生效
	return auth.NewService(s.app).CompleteLogin(ctx, t.ID, &u, ip, ua, "三方登录 ("+providerKey+")")
}

func (s *Service) provisionUserWithSocial(ctx context.Context, t *model.Tenant, providerKey string, ext *pkgoauth.ExternalUser, ip string) (*model.User, error) {
	// 耗时 bcrypt 哈希放在事务行锁之外
	hash, err := security.HashPassword(pkgoauth.RandomToken(24))
	if err != nil {
		return nil, err
	}
	var dept model.Dept
	_ = db.From(ctx).Where("status = ?", model.StatusEnabled).Order("parent_id, sort, id").First(&dept).Error
	defaultRoleID, hasRole := auth.NewService(s.app).ResolveDefaultRegisterRole(ctx)

	now := time.Now().UTC()
	uname := "u_" + pkgoauth.RandomToken(8)
	nick := ext.Nickname
	if nick == "" {
		nick = uname
	}
	extEmail, userAvatar := sanitizeSocialProfile(ext)
	userEmail := ""
	if ext.EmailVerified && extEmail != "" {
		if user.CheckContactUnique(ctx, extEmail, "", 0) == nil {
			userEmail = extEmail
		}
	}
	u := &model.User{
		DeptID:       dept.ID,
		Username:     uname,
		PasswordHash: hash,
		Nickname:     nick,
		Email:        userEmail,
		Avatar:       userAvatar,
		Status:       model.StatusEnabled,
		PwdChangedAt: &now,
		LastLoginAt:  &now,
		LastLoginIP:  ip,
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := s.app.Tenants.CheckAndLockUserQuotaTx(ctx, tx, t.ID); err != nil {
			return err
		}
		if u.Email != "" && user.CheckContactUniqueTx(tx, u.Email, "", 0) != nil {
			u.Email = ""
		}
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		if hasRole {
			if err := tx.Create(&model.UserRole{UserID: u.ID, RoleID: defaultRoleID}).Error; err != nil {
				return err
			}
		}
		return tx.Create(&model.UserSocial{
			UserID:   u.ID,
			Provider: providerKey,
			OpenID:   ext.OpenID,
			UnionID:  ext.UnionID,
			Nickname: ext.Nickname,
			Email:    extEmail,
			Avatar:   userAvatar,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	s.app.Perm.BumpCurrent(ctx)
	return u, nil
}

func (s *Service) ListMine(ctx context.Context) ([]UserSocialDTO, error) {
	uid := ctxkit.UserID(ctx)
	var rows []model.UserSocial
	if err := db.From(ctx).Where("user_id = ?", uid).Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]UserSocialDTO, len(rows))
	for i, r := range rows {
		out[i] = UserSocialDTO{
			ID: r.ID, Provider: r.Provider, OpenID: r.OpenID,
			Nickname: r.Nickname, Email: r.Email, Avatar: r.Avatar, CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (s *Service) BindMine(ctx context.Context, providerKey string, req *CallbackRequest) error {
	p, err := s.provider(providerKey)
	if err != nil {
		return err
	}
	st, err := s.consumeState(ctx, providerKey, req.State)
	if err != nil {
		return err
	}
	if st.Intent != "bind" {
		return errs.Biz("授权状态仅用于三方登录，请从个人中心重新发起绑定")
	}
	if st.TenantID == 0 || st.TenantID != ctxkit.MustTenantID(ctx) {
		return errs.Biz("授权状态所属租户不匹配")
	}
	if st.UserID == 0 || st.UserID != ctxkit.UserID(ctx) {
		return errs.Biz("授权状态与当前登录用户不匹配")
	}
	ext, err := p.ExchangeAndFetchUser(ctx, req.Code, st.Verifier, st.RedirectURI)
	if err != nil {
		return errs.Biz("三方授权验证失败：%s", err.Error())
	}
	var existing model.UserSocial
	findErr := db.From(ctx).Where("provider = ? AND open_id = ?", providerKey, ext.OpenID).First(&existing).Error
	if findErr == nil {
		if existing.UserID == ctxkit.UserID(ctx) {
			return nil
		}
		return errs.Conflict("该三方账号已被其他用户绑定")
	}
	if !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return findErr
	}
	extEmail, extAvatar := sanitizeSocialProfile(ext)
	return db.From(ctx).Create(&model.UserSocial{
		UserID:   ctxkit.UserID(ctx),
		Provider: providerKey,
		OpenID:   ext.OpenID,
		UnionID:  ext.UnionID,
		Nickname: ext.Nickname,
		Email:    extEmail,
		Avatar:   extAvatar,
	}).Error
}

func (s *Service) UnbindMine(ctx context.Context, id types.ID) error {
	uid := ctxkit.UserID(ctx)
	res := db.From(ctx).Where("id = ? AND user_id = ?", id, uid).Delete(&model.UserSocial{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("绑定账号")
	}
	return nil
}

// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) ListProviders(c *gin.Context) {
	resp.OK(c, h.svc.ListProviders())
}

func (h *Handler) Authorize(c *gin.Context) {
	out, err := h.svc.Authorize(
		c.Request.Context(),
		c.Param("provider"),
		c.Query("tenantCode"),
		c.Query("redirectUri"),
		c.GetHeader("Authorization"),
	)
	httpx.Data(c, out, err)
}

func (h *Handler) Callback(c *gin.Context) {
	req, ok := httpx.JSON[CallbackRequest](c)
	if !ok {
		return
	}
	tokens, err := h.svc.Callback(c.Request.Context(), c.Param("provider"), req, c.ClientIP(), c.Request.UserAgent())
	httpx.Data(c, tokens, err)
}

func (h *Handler) ListMine(c *gin.Context) {
	out, err := h.svc.ListMine(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) BindMine(c *gin.Context) {
	req, ok := httpx.JSON[CallbackRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.BindMine(c.Request.Context(), c.Param("provider"), req))
}

func (h *Handler) UnbindMine(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UnbindMine(c.Request.Context(), id))
}
