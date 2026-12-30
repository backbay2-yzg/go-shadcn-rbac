package notify

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/i18n"
	"rbac/server/internal/pkg/idgen"
	pkgnotify "rbac/server/internal/pkg/notify"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/strx"
	"rbac/server/internal/pkg/types"
)

// ---------------- DTO ----------------

type ChannelDTO struct {
	ID          types.ID  `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	ChannelType string    `json:"channelType"`
	Driver      string    `json:"driver"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Username    string    `json:"username"`
	From        string    `json:"from"`
	AccountSID  string    `json:"accountSid"`
	Endpoint    string    `json:"endpoint"`
	SignName    string    `json:"signName"`
	HasSecret   bool      `json:"hasSecret"`
	IsDefault   bool      `json:"isDefault"`
	Inherited   bool      `json:"inherited"`
	Status      int16     `json:"status"`
	Remark      string    `json:"remark"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ChannelSaveRequest struct {
	Code        string `json:"code" binding:"required,min=2,max=64,lowercode"`
	Name        string `json:"name" binding:"required,max=128"`
	ChannelType string `json:"channelType" binding:"required,oneof=email sms"`
	Driver      string `json:"driver" binding:"required,oneof=console smtp twilio aliyun tencent"`
	Host        string `json:"host" binding:"max=255"`
	Port        int    `json:"port"`
	Username    string `json:"username" binding:"max=128"`
	Password    string `json:"password" binding:"max=255"`
	From        string `json:"from" binding:"max=128"`
	AccountSID  string `json:"accountSid" binding:"max=128"`
	AuthToken   string `json:"authToken" binding:"max=255"`
	Endpoint    string `json:"endpoint" binding:"max=255"`
	SignName    string `json:"signName" binding:"max=64"`
	IsDefault   bool   `json:"isDefault"`
	Status      int16  `json:"status" binding:"required,oneof=1 2"`
	Remark      string `json:"remark" binding:"max=255"`
}

type TemplateListQuery struct {
	query.PageQuery
	Keyword     string `form:"keyword"`
	ChannelType string `form:"channelType" binding:"omitempty,oneof=email sms"`
	Locale      string `form:"locale"`
}

type TemplateDTO struct {
	ID                 types.ID  `json:"id"`
	Code               string    `json:"code"`
	Locale             string    `json:"locale"`
	ChannelType        string    `json:"channelType"`
	Name               string    `json:"name"`
	Subject            string    `json:"subject"`
	Content            string    `json:"content"`
	SignName           string    `json:"signName"`
	ProviderTemplateID string    `json:"providerTemplateId"`
	Inherited          bool      `json:"inherited"`
	Overridden         bool      `json:"overridden"`
	Status             int16     `json:"status"`
	Remark             string    `json:"remark"`
	CreatedAt          time.Time `json:"createdAt"`
}

type TemplateSaveRequest struct {
	Code               string `json:"code" binding:"required,min=2,max=64,lowercode"`
	Locale             string `json:"locale" binding:"required,locale"`
	ChannelType        string `json:"channelType" binding:"required,oneof=email sms"`
	Name               string `json:"name" binding:"required,max=128"`
	Subject            string `json:"subject" binding:"max=200"`
	Content            string `json:"content" binding:"required,max=10000"`
	SignName           string `json:"signName" binding:"max=64"`
	ProviderTemplateID string `json:"providerTemplateId" binding:"max=128"`
	Status             int16  `json:"status" binding:"required,oneof=1 2"`
	Remark             string `json:"remark" binding:"max=255"`
}

type LogListQuery struct {
	query.PageQuery
	Keyword     string `form:"keyword"`
	ChannelType string `form:"channelType" binding:"omitempty,oneof=email sms"`
	Status      int16  `form:"status" binding:"omitempty,oneof=1 2"`
}

type LogDTO struct {
	ID           types.ID  `json:"id"`
	ChannelType  string    `json:"channelType"`
	Driver       string    `json:"driver"`
	TemplateCode string    `json:"templateCode"`
	Locale       string    `json:"locale"`
	Recipient    string    `json:"recipient"`
	Subject      string    `json:"subject"`
	Content      string    `json:"content"`
	Status       int16     `json:"status"`
	ErrorMessage string    `json:"errorMessage"`
	CreatedAt    time.Time `json:"createdAt"`
}

type SendRequest struct {
	TemplateCode  string            `json:"templateCode" binding:"required,max=64"`
	Locale        string            `json:"locale" binding:"omitempty,locale"`
	Recipient     string            `json:"recipient" binding:"required,max=191"`
	Vars          map[string]string `json:"vars"`
	SensitiveKeys []string          `json:"-"` // 内部调用方标记需在发送日志中脱敏的模板变量键
}

// ---------------- Service ----------------

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) isPlatform(ctx context.Context) bool {
	return s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx))
}

func (s *Service) platformCtx(ctx context.Context) context.Context {
	return ctxkit.WithTenant(ctx, s.app.Tenants.DefaultID())
}

func validateTemplateMeta(signName, providerTemplateID string) error {
	if strings.ContainsAny(signName, "\r\n\x00") {
		return errs.Validation(errs.FieldError{Field: "signName", Message: "短信签名包含非法字符"})
	}
	if strings.ContainsAny(providerTemplateID, "\r\n\x00") {
		return errs.Validation(errs.FieldError{Field: "providerTemplateId", Message: "云厂商模板 ID 包含非法字符"})
	}
	return nil
}

func (s *Service) secretKey() string {
	return s.app.Cfg.EffectiveEncryptionKey()
}

func (s *Service) decodeConfig(raw *string) (pkgnotify.Config, error) {
	cfg := pkgnotify.Config{
		AllowPrivateOutbound: s.app.Cfg.Security.AllowPrivateOutbound,
	}
	if raw == nil || *raw == "" {
		return cfg, nil
	}
	parsed, err := security.DecryptJSON[pkgnotify.Config](s.secretKey(), *raw)
	if err != nil {
		return cfg, err
	}
	parsed.AllowPrivateOutbound = s.app.Cfg.Security.AllowPrivateOutbound
	return parsed, nil
}

func (s *Service) encodeConfig(cfg pkgnotify.Config) (*string, error) {
	enc, err := security.EncryptJSON(s.secretKey(), cfg)
	if err != nil {
		return nil, err
	}
	return &enc, nil
}

func validateChannelDriver(channelType, driver string) error {
	switch driver {
	case "console":
		return nil
	case "smtp":
		if channelType != "email" {
			return errs.Validation(errs.FieldError{Field: "driver", Message: "smtp 驱动仅支持 email 渠道类型"})
		}
	case "twilio", "aliyun", "tencent":
		if channelType != "sms" {
			return errs.Validation(errs.FieldError{Field: "driver", Message: driver + " 驱动仅支持 sms 渠道类型"})
		}
	default:
		return errs.Validation(errs.FieldError{Field: "driver", Message: "不支持的通知驱动"})
	}
	return nil
}

func (s *Service) toChannelDTO(m *model.NotifyChannel) ChannelDTO {
	cfg, err := s.decodeConfig(m.ConfigJSON)
	if err != nil {
		slog.Warn("decode notify channel config failed", "channelId", m.ID, "code", m.Code, "error", err)
	}
	return ChannelDTO{
		ID:          m.ID,
		Code:        m.Code,
		Name:        m.Name,
		ChannelType: m.ChannelType,
		Driver:      m.Driver,
		Host:        cfg.Host,
		Port:        cfg.Port,
		Username:    cfg.Username,
		From:        cfg.From,
		AccountSID:  cfg.AccountSID,
		Endpoint:    cfg.Endpoint,
		SignName:    cfg.SignName,
		HasSecret:   cfg.Password != "" || cfg.AuthToken != "",
		IsDefault:   m.IsDefault,
		Inherited:   false,
		Status:      m.Status,
		Remark:      m.Remark,
		CreatedAt:   m.CreatedAt,
	}
}

// toInheritedChannelDTO 将平台兜底渠道脱敏后暴露给普通租户（不泄露平台主机/端点/账号/密钥）。
func (s *Service) toInheritedChannelDTO(m *model.NotifyChannel) ChannelDTO {
	return ChannelDTO{
		ID:          m.ID,
		Code:        m.Code,
		Name:        m.Name,
		ChannelType: m.ChannelType,
		Driver:      m.Driver,
		HasSecret:   false,
		IsDefault:   true,
		Inherited:   true,
		Status:      m.Status,
		Remark:      m.Remark,
		CreatedAt:   m.CreatedAt,
	}
}

func (s *Service) ListChannels(ctx context.Context) ([]ChannelDTO, error) {
	var rows []model.NotifyChannel
	if err := db.From(ctx).Order("channel_type, is_default DESC, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ChannelDTO, 0, len(rows)+2)
	hasEnabled := map[string]bool{}
	for i := range rows {
		if rows[i].Status == model.StatusEnabled {
			hasEnabled[rows[i].ChannelType] = true
		}
		out = append(out, s.toChannelDTO(&rows[i]))
	}
	if !s.isPlatform(ctx) {
		pctx := s.platformCtx(ctx)
		for _, ct := range []string{"email", "sms"} {
			if hasEnabled[ct] {
				continue
			}
			var pch model.NotifyChannel
			err := db.From(pctx).
				Where("channel_type = ? AND status = ?", ct, model.StatusEnabled).
				Order("is_default DESC, id").First(&pch).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out = append(out, s.toInheritedChannelDTO(&pch))
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].ChannelType != out[j].ChannelType {
				return out[i].ChannelType < out[j].ChannelType
			}
			if out[i].Inherited != out[j].Inherited {
				return !out[i].Inherited
			}
			if out[i].IsDefault != out[j].IsDefault {
				return out[i].IsDefault
			}
			return out[i].ID < out[j].ID
		})
	}
	return out, nil
}

func (s *Service) CreateChannel(ctx context.Context, req *ChannelSaveRequest) (types.ID, error) {
	if err := validateChannelDriver(req.ChannelType, req.Driver); err != nil {
		return 0, err
	}
	if req.IsDefault && req.Status != model.StatusEnabled {
		return 0, errs.Biz("默认通知渠道不能停用")
	}
	code := strings.TrimSpace(req.Code)
	var dup int64
	if err := db.From(ctx).Model(&model.NotifyChannel{}).Where("code = ?", code).Count(&dup).Error; err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, errs.Conflict("渠道编码 %s 已存在", code)
	}
	cfg := pkgnotify.Config{
		Host:                 strings.TrimSpace(req.Host),
		Port:                 req.Port,
		Username:             strings.TrimSpace(req.Username),
		Password:             req.Password,
		From:                 strings.TrimSpace(req.From),
		AccountSID:           strings.TrimSpace(req.AccountSID),
		AuthToken:            req.AuthToken,
		Endpoint:             strings.TrimSpace(req.Endpoint),
		SignName:             strings.TrimSpace(req.SignName),
		AllowPrivateOutbound: s.app.Cfg.Security.AllowPrivateOutbound,
	}
	if _, err := pkgnotify.Build(req.Driver, cfg); err != nil {
		return 0, errs.Validation(errs.FieldError{Field: "driver", Message: err.Error()})
	}
	enc, err := s.encodeConfig(cfg)
	if err != nil {
		return 0, err
	}
	m := &model.NotifyChannel{
		Code:        code,
		Name:        strings.TrimSpace(req.Name),
		ChannelType: req.ChannelType,
		Driver:      req.Driver,
		ConfigJSON:  enc,
		IsDefault:   req.IsDefault,
		Status:      req.Status,
		Remark:      req.Remark,
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if req.IsDefault {
			if err := tx.Model(&model.NotifyChannel{}).
				Where("channel_type = ? AND is_default = ?", req.ChannelType, true).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(m).Error
	})
	return m.ID, err
}

func (s *Service) UpdateChannel(ctx context.Context, id types.ID, req *ChannelSaveRequest) error {
	if err := validateChannelDriver(req.ChannelType, req.Driver); err != nil {
		return err
	}
	if req.IsDefault && req.Status != model.StatusEnabled {
		return errs.Biz("默认通知渠道不能停用")
	}
	var existing model.NotifyChannel
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("通知渠道")
		}
		return err
	}
	code := strings.TrimSpace(req.Code)
	var dup int64
	if err := db.From(ctx).Model(&model.NotifyChannel{}).Where("code = ? AND id <> ?", code, id).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return errs.Conflict("渠道编码 %s 已存在", code)
	}
	prevCfg, decErr := s.decodeConfig(existing.ConfigJSON)
	if decErr != nil {
		slog.Warn("decode existing notify channel config failed during update", "channelId", id, "error", decErr)
	}
	pwd := req.Password
	if pwd == "" {
		pwd = prevCfg.Password
	}
	tok := req.AuthToken
	if tok == "" {
		tok = prevCfg.AuthToken
	}
	cfg := pkgnotify.Config{
		Host:                 strings.TrimSpace(req.Host),
		Port:                 req.Port,
		Username:             strings.TrimSpace(req.Username),
		Password:             pwd,
		From:                 strings.TrimSpace(req.From),
		AccountSID:           strings.TrimSpace(req.AccountSID),
		AuthToken:            tok,
		Endpoint:             strings.TrimSpace(req.Endpoint),
		SignName:             strings.TrimSpace(req.SignName),
		AllowPrivateOutbound: s.app.Cfg.Security.AllowPrivateOutbound,
	}
	if _, err := pkgnotify.Build(req.Driver, cfg); err != nil {
		return errs.Validation(errs.FieldError{Field: "driver", Message: err.Error()})
	}
	enc, err := s.encodeConfig(cfg)
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if req.IsDefault {
			if err := tx.Model(&model.NotifyChannel{}).
				Where("channel_type = ? AND is_default = ? AND id <> ?", req.ChannelType, true, id).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Model(&model.NotifyChannel{}).Where("id = ?", id).Updates(map[string]any{
			"code":         code,
			"name":         strings.TrimSpace(req.Name),
			"channel_type": req.ChannelType,
			"driver":       req.Driver,
			"config_json":  *enc,
			"is_default":   req.IsDefault,
			"status":       req.Status,
			"remark":       req.Remark,
		}).Error
	})
}

func (s *Service) DeleteChannel(ctx context.Context, id types.ID) error {
	var existing model.NotifyChannel
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("通知渠道")
		}
		return err
	}
	if existing.IsDefault && s.isPlatform(ctx) {
		return errs.Biz("默认渠道不可直接删除，请先切换默认渠道")
	}
	return db.From(ctx).Delete(&model.NotifyChannel{}, id).Error
}

// ---------------- Templates ----------------

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func tplKey(code, locale string) string {
	return code + "\x00" + locale
}

func toTemplateDTO(r *model.NotifyTemplate, inherited, overridden bool) TemplateDTO {
	return TemplateDTO{
		ID:                 r.ID,
		Code:               r.Code,
		Locale:             r.Locale,
		ChannelType:        r.ChannelType,
		Name:               r.Name,
		Subject:            r.Subject,
		Content:            derefStr(r.Content),
		SignName:           r.SignName,
		ProviderTemplateID: r.ProviderTemplateID,
		Inherited:          inherited,
		Overridden:         overridden,
		Status:             r.Status,
		Remark:             r.Remark,
		CreatedAt:          r.CreatedAt,
	}
}

func applyTemplateFilters(tx *gorm.DB, q *TemplateListQuery) *gorm.DB {
	tx = tx.Scopes(query.Like(q.Keyword, "code", "name", "subject", "sign_name", "provider_template_id"))
	if q.ChannelType != "" {
		tx = tx.Where("channel_type = ?", q.ChannelType)
	}
	if q.Locale != "" {
		tx = tx.Where("locale = ?", q.Locale)
	}
	return tx
}

func (s *Service) ListTemplates(ctx context.Context, q *TemplateListQuery) ([]TemplateDTO, int64, error) {
	if s.isPlatform(ctx) {
		tx := applyTemplateFilters(db.From(ctx).Model(&model.NotifyTemplate{}), q)
		var total int64
		if err := tx.Count(&total).Error; err != nil {
			return nil, 0, err
		}
		var rows []model.NotifyTemplate
		if err := tx.Order("code, locale, id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
			return nil, 0, err
		}
		out := make([]TemplateDTO, len(rows))
		for i := range rows {
			out[i] = toTemplateDTO(&rows[i], false, false)
		}
		return out, total, nil
	}

	// 普通租户视图：合并本租户模板 + 未被本租户占用的平台启用默认模板
	type keyRow struct {
		Code   string
		Locale string
	}
	var ownedKeyRows []keyRow
	if err := db.From(ctx).Model(&model.NotifyTemplate{}).Select("code", "locale").Find(&ownedKeyRows).Error; err != nil {
		return nil, 0, err
	}
	ownedKeys := make(map[string]bool, len(ownedKeyRows))
	for _, k := range ownedKeyRows {
		ownedKeys[tplKey(k.Code, k.Locale)] = true
	}

	pctx := s.platformCtx(ctx)
	var platActiveKeyRows []keyRow
	if err := db.From(pctx).Model(&model.NotifyTemplate{}).
		Select("code", "locale").Where("status = ?", model.StatusEnabled).Find(&platActiveKeyRows).Error; err != nil {
		return nil, 0, err
	}
	platActiveKeys := make(map[string]bool, len(platActiveKeyRows))
	for _, k := range platActiveKeyRows {
		platActiveKeys[tplKey(k.Code, k.Locale)] = true
	}

	var tenantRows []model.NotifyTemplate
	if err := applyTemplateFilters(db.From(ctx).Model(&model.NotifyTemplate{}), q).Find(&tenantRows).Error; err != nil {
		return nil, 0, err
	}
	var platRows []model.NotifyTemplate
	if err := applyTemplateFilters(db.From(pctx).Model(&model.NotifyTemplate{}).Where("status = ?", model.StatusEnabled), q).Find(&platRows).Error; err != nil {
		return nil, 0, err
	}

	merged := make([]TemplateDTO, 0, len(tenantRows)+len(platRows))
	for i := range tenantRows {
		r := &tenantRows[i]
		merged = append(merged, toTemplateDTO(r, false, platActiveKeys[tplKey(r.Code, r.Locale)]))
	}
	for i := range platRows {
		r := &platRows[i]
		if ownedKeys[tplKey(r.Code, r.Locale)] {
			continue
		}
		merged = append(merged, toTemplateDTO(r, true, false))
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Code != merged[j].Code {
			return merged[i].Code < merged[j].Code
		}
		if merged[i].Locale != merged[j].Locale {
			return merged[i].Locale < merged[j].Locale
		}
		return merged[i].ID < merged[j].ID
	})

	total := int64(len(merged))
	pq := q.PageQuery
	pq.Normalize()
	start := pq.Offset()
	if start >= len(merged) {
		return []TemplateDTO{}, total, nil
	}
	end := start + pq.PageSize
	if end > len(merged) {
		end = len(merged)
	}
	return merged[start:end], total, nil
}

func (s *Service) CreateTemplate(ctx context.Context, req *TemplateSaveRequest) (types.ID, error) {
	code := strings.TrimSpace(req.Code)
	signName := strings.TrimSpace(req.SignName)
	providerTplID := strings.TrimSpace(req.ProviderTemplateID)
	if err := validateTemplateMeta(signName, providerTplID); err != nil {
		return 0, err
	}
	var dup int64
	if err := db.From(ctx).Model(&model.NotifyTemplate{}).
		Where("code = ? AND locale = ?", code, req.Locale).Count(&dup).Error; err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, errs.Conflict("模板 %s (%s) 已存在", code, req.Locale)
	}
	c := req.Content
	m := &model.NotifyTemplate{
		Code:               code,
		Locale:             req.Locale,
		ChannelType:        req.ChannelType,
		Name:               strings.TrimSpace(req.Name),
		Subject:            strings.TrimSpace(req.Subject),
		Content:            &c,
		SignName:           signName,
		ProviderTemplateID: providerTplID,
		Status:             req.Status,
		Remark:             req.Remark,
	}
	if err := db.From(ctx).Create(m).Error; err != nil {
		return 0, err
	}
	return m.ID, nil
}

func (s *Service) UpdateTemplate(ctx context.Context, id types.ID, req *TemplateSaveRequest) error {
	code := strings.TrimSpace(req.Code)
	signName := strings.TrimSpace(req.SignName)
	providerTplID := strings.TrimSpace(req.ProviderTemplateID)
	if err := validateTemplateMeta(signName, providerTplID); err != nil {
		return err
	}
	var existing model.NotifyTemplate
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("消息模板")
		}
		return err
	}
	var dup int64
	if err := db.From(ctx).Model(&model.NotifyTemplate{}).
		Where("code = ? AND locale = ? AND id <> ?", code, req.Locale, id).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return errs.Conflict("模板 %s (%s) 已存在", code, req.Locale)
	}
	return db.From(ctx).Model(&model.NotifyTemplate{}).Where("id = ?", id).Updates(map[string]any{
		"code":                 code,
		"locale":               req.Locale,
		"channel_type":         req.ChannelType,
		"name":                 strings.TrimSpace(req.Name),
		"subject":              strings.TrimSpace(req.Subject),
		"content":              req.Content,
		"sign_name":            signName,
		"provider_template_id": providerTplID,
		"status":               req.Status,
		"remark":               req.Remark,
	}).Error
}

func (s *Service) DeleteTemplate(ctx context.Context, id types.ID) error {
	res := db.From(ctx).Delete(&model.NotifyTemplate{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("消息模板")
	}
	return nil
}

// ---------------- Send & Logs ----------------

func validateRecipient(channelType, recipient string) error {
	if recipient == "" || strings.ContainsAny(recipient, "\r\n\x00") {
		return errs.Validation(errs.FieldError{Field: "recipient", Message: "接收地址包含非法字符"})
	}
	if channelType == "email" {
		addr, err := mail.ParseAddress(recipient)
		if err != nil || addr.Address != recipient {
			return errs.Validation(errs.FieldError{Field: "recipient", Message: "邮箱地址格式不正确"})
		}
	}
	return nil
}

func redactVarsForLog(tplCode string, vars map[string]string, sensitiveKeys []string) map[string]string {
	if len(vars) == 0 {
		return vars
	}
	redact := map[string]bool{}
	for _, k := range sensitiveKeys {
		redact[k] = true
	}
	// 验证码类模板默认强制脱敏 code 占位符，杜绝明文 OTP 落库及经 /notify/logs 泄露
	if tplCode == "auth_verify_email" || tplCode == "auth_verify_sms" {
		redact["code"] = true
	}
	if len(redact) == 0 {
		return vars
	}
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		if redact[k] {
			out[k] = "******"
		} else {
			out[k] = v
		}
	}
	return out
}

// resolveTemplate 按「当前租户精确语言 -> 平台精确语言 -> 当前租户任意语言 -> 平台任意语言」解析启用模板。
// 若当前租户已对精确 (code, loc) 创建自有记录但已停用，直接报错而不静默回退到平台模板（跨语言回退不受影响）。
func (s *Service) resolveTemplate(ctx context.Context, code, loc string) (*model.NotifyTemplate, error) {
	isPlat := s.isPlatform(ctx)
	if !isPlat {
		var own model.NotifyTemplate
		err := db.From(ctx).Where("code = ? AND locale = ?", code, loc).First(&own).Error
		if err == nil {
			if own.Status != model.StatusEnabled {
				return nil, errs.Biz("该消息模板已停用")
			}
			return &own, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	find := func(qctx context.Context, exactLocale bool) (*model.NotifyTemplate, error) {
		var tpl model.NotifyTemplate
		tx := db.From(qctx).Where("code = ? AND status = ?", code, model.StatusEnabled)
		if exactLocale {
			tx = tx.Where("locale = ?", loc)
		} else {
			tx = tx.Order("id")
		}
		if err := tx.First(&tpl).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil
			}
			return nil, err
		}
		return &tpl, nil
	}

	if isPlat {
		if tpl, err := find(ctx, true); err != nil || tpl != nil {
			return tpl, err
		}
	} else {
		if tpl, err := find(s.platformCtx(ctx), true); err != nil || tpl != nil {
			return tpl, err
		}
	}
	if tpl, err := find(ctx, false); err != nil || tpl != nil {
		return tpl, err
	}
	if !isPlat {
		if tpl, err := find(s.platformCtx(ctx), false); err != nil || tpl != nil {
			return tpl, err
		}
	}
	return nil, errs.NotFound("消息模板")
}

// resolveChannel 按「当前租户启用渠道 -> 平台启用渠道」解析发送渠道，均不存在时返回 nil（由调用方回退 ConsoleDriver）。
func (s *Service) resolveChannel(ctx context.Context, channelType string) (*model.NotifyChannel, error) {
	find := func(qctx context.Context) (*model.NotifyChannel, error) {
		var ch model.NotifyChannel
		err := db.From(qctx).
			Where("channel_type = ? AND status = ?", channelType, model.StatusEnabled).
			Order("is_default DESC, id").First(&ch).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &ch, nil
	}
	if ch, err := find(ctx); err != nil || ch != nil {
		return ch, err
	}
	if !s.isPlatform(ctx) {
		return find(s.platformCtx(ctx))
	}
	return nil, nil
}

// SendTemplate 按模板编码与语言发送通知，并记录脱敏后的 sys_notify_log（供 API 与自助验证码发送复用）。
func (s *Service) SendTemplate(ctx context.Context, req *SendRequest) (*LogDTO, error) {
	if len(req.Vars) > 50 {
		return nil, errs.Validation(errs.FieldError{Field: "vars", Message: "模板变量数量超过限制"})
	}
	for k, v := range req.Vars {
		if len([]rune(v)) > 1000 {
			return nil, errs.Validation(errs.FieldError{Field: "vars." + k, Message: "长度不能超过 1000"})
		}
	}
	loc := req.Locale
	if loc == "" {
		loc = ctxkit.Locale(ctx)
	}
	if loc == "" {
		loc = i18n.DefaultLocale
	}
	tpl, err := s.resolveTemplate(ctx, strings.TrimSpace(req.TemplateCode), loc)
	if err != nil {
		return nil, err
	}

	recipient := strings.TrimSpace(req.Recipient)
	if err := validateRecipient(tpl.ChannelType, recipient); err != nil {
		return nil, err
	}

	subject := pkgnotify.RenderTemplate(tpl.Subject, req.Vars)
	content := pkgnotify.RenderTemplate(derefStr(tpl.Content), req.Vars)
	maskedVars := redactVarsForLog(tpl.Code, req.Vars, req.SensitiveKeys)
	logSubject := strx.TruncateUTF8(pkgnotify.RenderTemplate(tpl.Subject, maskedVars), 200)
	logContent := strx.TruncateUTF8(pkgnotify.RenderTemplate(derefStr(tpl.Content), maskedVars), 65000)

	var (
		driverName  = "console"
		channelSign string
		drv         pkgnotify.Driver
		sendErr     error
	)
	ch, chErr := s.resolveChannel(ctx, tpl.ChannelType)
	if chErr != nil {
		return nil, chErr
	}
	if ch == nil {
		drv = pkgnotify.ConsoleDriver{}
	} else {
		driverName = ch.Driver
		cfg, decErr := s.decodeConfig(ch.ConfigJSON)
		if decErr != nil {
			sendErr = decErr
		} else {
			channelSign = strings.TrimSpace(cfg.SignName)
			drv, sendErr = pkgnotify.Build(ch.Driver, cfg)
		}
	}

	signName := strings.TrimSpace(tpl.SignName)
	if signName == "" {
		signName = channelSign
	}

	if sendErr == nil {
		sendErr = drv.Send(ctx, pkgnotify.Message{
			ChannelType:        tpl.ChannelType,
			Recipient:          recipient,
			Subject:            subject,
			Content:            content,
			SignName:           signName,
			ProviderTemplateID: strings.TrimSpace(tpl.ProviderTemplateID),
			TemplateParams:     req.Vars,
		})
	}
	status := int16(model.StatusEnabled)
	errMsg := ""
	if sendErr != nil {
		status = int16(model.StatusDisabled)
		errMsg = strx.TruncateUTF8(sendErr.Error(), 500)
	}
	cCopy := logContent
	logRec := &model.NotifyLog{
		ID:           idgen.Next(),
		ChannelType:  tpl.ChannelType,
		Driver:       driverName,
		TemplateCode: tpl.Code,
		Locale:       tpl.Locale,
		Recipient:    recipient,
		Subject:      logSubject,
		Content:      &cCopy,
		Status:       status,
		ErrorMessage: errMsg,
		CreatedAt:    time.Now().UTC(),
	}
	if err := db.From(ctx).Create(logRec).Error; err != nil {
		return nil, err
	}
	dto := &LogDTO{
		ID:           logRec.ID,
		ChannelType:  logRec.ChannelType,
		Driver:       logRec.Driver,
		TemplateCode: logRec.TemplateCode,
		Locale:       logRec.Locale,
		Recipient:    logRec.Recipient,
		Subject:      logRec.Subject,
		Content:      logContent,
		Status:       logRec.Status,
		ErrorMessage: logRec.ErrorMessage,
		CreatedAt:    logRec.CreatedAt,
	}
	if sendErr != nil {
		return dto, errs.Biz("发送失败：%s", errMsg)
	}
	return dto, nil
}

func (s *Service) ListLogs(ctx context.Context, q *LogListQuery) ([]LogDTO, int64, error) {
	tx := db.From(ctx).Model(&model.NotifyLog{}).
		Scopes(query.Like(q.Keyword, "recipient", "template_code", "subject"), query.Eq("status", q.Status))
	if q.ChannelType != "" {
		tx = tx.Where("channel_type = ?", q.ChannelType)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.NotifyLog
	if err := tx.Order("created_at DESC, id DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]LogDTO, len(rows))
	for i, r := range rows {
		out[i] = LogDTO{
			ID:           r.ID,
			ChannelType:  r.ChannelType,
			Driver:       r.Driver,
			TemplateCode: r.TemplateCode,
			Locale:       r.Locale,
			Recipient:    r.Recipient,
			Subject:      r.Subject,
			Content:      derefStr(r.Content),
			Status:       r.Status,
			ErrorMessage: r.ErrorMessage,
			CreatedAt:    r.CreatedAt,
		}
	}
	return out, total, nil
}

// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) ListChannels(c *gin.Context) {
	out, err := h.svc.ListChannels(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) CreateChannel(c *gin.Context) {
	req, ok := httpx.JSON[ChannelSaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.CreateChannel(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) UpdateChannel(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[ChannelSaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateChannel(c.Request.Context(), id, req))
}

func (h *Handler) DeleteChannel(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DeleteChannel(c.Request.Context(), id))
}

func (h *Handler) ListTemplates(c *gin.Context) {
	q, ok := httpx.PageQuery[TemplateListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListTemplates(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) CreateTemplate(c *gin.Context) {
	req, ok := httpx.JSON[TemplateSaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.CreateTemplate(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) UpdateTemplate(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[TemplateSaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateTemplate(c.Request.Context(), id, req))
}

func (h *Handler) DeleteTemplate(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DeleteTemplate(c.Request.Context(), id))
}

func (h *Handler) ListLogs(c *gin.Context) {
	q, ok := httpx.PageQuery[LogListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListLogs(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) Send(c *gin.Context) {
	req, ok := httpx.JSON[SendRequest](c)
	if !ok {
		return
	}
	out, err := h.svc.SendTemplate(c.Request.Context(), req)
	httpx.Data(c, out, err)
}
