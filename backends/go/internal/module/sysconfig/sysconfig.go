package sysconfig

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/configsvc"
)

var configKeyRe = regexp.MustCompile(`^[a-z][a-zA-Z0-9._-]{1,127}$`)

// ---------------- DTO ----------------

type ListQuery struct {
	query.PageQuery
	Keyword   string `form:"keyword"`
	GroupName string `form:"groupName"`
}

type SaveRequest struct {
	Key           string `json:"key" binding:"required,min=2,max=128"`
	Name          string `json:"name" binding:"required,max=128"`
	Value         string `json:"value" binding:"max=16000"`
	ValueType     string `json:"valueType" binding:"required,oneof=string int bool json"`
	GroupName     string `json:"groupName" binding:"max=64"`
	Overridable   bool   `json:"overridable"`
	PublicVisible bool   `json:"publicVisible"`
	Remark        string `json:"remark" binding:"max=255"`
}

type OverrideRequest struct {
	Value string `json:"value" binding:"max=16000"`
}

type ItemDTO struct {
	ID             types.ID  `json:"id"`
	Key            string    `json:"key"`
	Name           string    `json:"name"`
	GlobalValue    string    `json:"globalValue"`
	OverrideValue  *string   `json:"overrideValue"`
	EffectiveValue string    `json:"effectiveValue"`
	Overridden     bool      `json:"overridden"`
	ValueType      string    `json:"valueType"`
	GroupName      string    `json:"groupName"`
	Overridable    bool      `json:"overridable"`
	PublicVisible  bool      `json:"publicVisible"`
	Builtin        bool      `json:"builtin"`
	Remark         string    `json:"remark"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// ---------------- Service ----------------

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) List(ctx context.Context, q *ListQuery) ([]ItemDTO, int64, error) {
	tid := ctxkit.MustTenantID(ctx)
	isPlatform := s.app.Tenants.IsPlatform(tid)

	tx := db.From(ctx).Model(&model.SysConfig{}).
		Scopes(query.Like(q.Keyword, "config_key", "name", "remark")).
		Scopes(query.Eq("group_name", strings.TrimSpace(q.GroupName)))
	if !isPlatform {
		tx = tx.Where("overridable = ?", true)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SysConfig
	if err := tx.Order("group_name, id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	overrides := map[string]model.TenantConfig{}
	if !isPlatform && len(rows) > 0 {
		keys := make([]string, len(rows))
		for i, r := range rows {
			keys[i] = r.ConfigKey
		}
		var ovs []model.TenantConfig
		if err := db.From(ctx).Where("config_key IN ?", keys).Find(&ovs).Error; err != nil {
			return nil, 0, err
		}
		for _, ov := range ovs {
			overrides[ov.ConfigKey] = ov
		}
	}

	out := make([]ItemDTO, len(rows))
	for i, r := range rows {
		gv := r.ValueString()
		item := ItemDTO{
			ID: r.ID, Key: r.ConfigKey, Name: r.Name, GlobalValue: gv,
			EffectiveValue: gv, ValueType: r.ValueType, GroupName: r.GroupName,
			Overridable: r.Overridable, PublicVisible: r.PublicVisible, Builtin: r.Builtin,
			Remark: r.Remark, UpdatedAt: r.UpdatedAt,
		}
		if ov, ok := overrides[r.ConfigKey]; ok {
			v := ov.ValueString()
			item.OverrideValue = &v
			item.EffectiveValue = v
			item.Overridden = true
			if ov.UpdatedAt.After(item.UpdatedAt) {
				item.UpdatedAt = ov.UpdatedAt
			}
		}
		out[i] = item
	}
	return out, total, nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	if !s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx)) {
		return 0, errs.ErrForbidden
	}
	req.Key = strings.TrimSpace(req.Key)
	if !configKeyRe.MatchString(req.Key) {
		return 0, errs.Validation(errs.FieldError{Field: "key", Message: "参数键格式不正确"})
	}
	if err := configsvc.ValidateValue(req.ValueType, req.Value); err != nil {
		return 0, err
	}
	if err := s.checkKeyUnique(ctx, req.Key, 0); err != nil {
		return 0, err
	}
	group := strings.TrimSpace(req.GroupName)
	if group == "" {
		group = "general"
	}
	val := req.Value
	cfg := &model.SysConfig{
		ConfigKey: req.Key, Name: strings.TrimSpace(req.Name), ConfigValue: &val,
		ValueType: req.ValueType, GroupName: group, Overridable: req.Overridable,
		PublicVisible: req.PublicVisible, Builtin: false, Remark: req.Remark,
	}
	if err := db.From(ctx).Create(cfg).Error; err != nil {
		return 0, err
	}
	s.app.Configs.BumpGlobal(ctx)
	return cfg.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	if !s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx)) {
		return errs.ErrForbidden
	}
	var cur model.SysConfig
	if err := db.From(ctx).First(&cur, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("参数")
		}
		return err
	}
	req.Key = strings.TrimSpace(req.Key)
	if !configKeyRe.MatchString(req.Key) {
		return errs.Validation(errs.FieldError{Field: "key", Message: "参数键格式不正确"})
	}
	if cur.Builtin && (cur.ConfigKey != req.Key || cur.ValueType != req.ValueType) {
		return errs.Biz("内置参数不能修改键名或类型")
	}
	if cur.ValueType != req.ValueType {
		// 平台级跨租户检查是否存在已有租户覆盖项，防止改类型后遗留不兼容的覆盖值
		var ovCnt int64
		if err := db.From(ctxkit.SkipTenant(ctx)).Model(&model.TenantConfig{}).
			Where("config_key = ?", cur.ConfigKey).Count(&ovCnt).Error; err != nil {
			return err
		}
		if ovCnt > 0 {
			return errs.Biz("存在租户覆盖值，不能修改参数类型")
		}
	}
	if err := configsvc.ValidateValue(req.ValueType, req.Value); err != nil {
		return err
	}
	if err := s.checkKeyUnique(ctx, req.Key, id); err != nil {
		return err
	}
	group := strings.TrimSpace(req.GroupName)
	if group == "" {
		group = "general"
	}
	err := db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.SysConfig{}).Where("id = ?", id).Updates(map[string]any{
			"config_key": req.Key, "name": strings.TrimSpace(req.Name), "config_value": req.Value,
			"value_type": req.ValueType, "group_name": group,
			"overridable": req.Overridable, "public_visible": req.PublicVisible, "remark": req.Remark,
		}).Error; err != nil {
			return err
		}
		if cur.ConfigKey != req.Key {
			// 平台级跨租户同步键名变更
			if err := tx.WithContext(ctxkit.SkipTenant(ctx)).Model(&model.TenantConfig{}).
				Where("config_key = ?", cur.ConfigKey).Update("config_key", req.Key).Error; err != nil {
				return err
			}
		}
		if cur.Overridable && !req.Overridable {
			// 取消可覆盖时清理各租户覆盖项（平台级跨租户清理）
			if err := tx.WithContext(ctxkit.SkipTenant(ctx)).
				Where("config_key = ?", req.Key).Delete(&model.TenantConfig{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.app.Configs.BumpGlobal(ctx)
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	if !s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx)) {
		return errs.ErrForbidden
	}
	var cur model.SysConfig
	if err := db.From(ctx).First(&cur, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("参数")
		}
		return err
	}
	if cur.Builtin {
		return errs.Biz("内置参数不能删除")
	}
	err := db.Tx(ctx, func(tx *gorm.DB) error {
		// 平台级跨租户清理租户覆盖记录
		if err := tx.WithContext(ctxkit.SkipTenant(ctx)).
			Where("config_key = ?", cur.ConfigKey).Delete(&model.TenantConfig{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.SysConfig{}, id).Error
	})
	if err != nil {
		return err
	}
	s.app.Configs.BumpGlobal(ctx)
	return nil
}

func (s *Service) SetOverride(ctx context.Context, id types.ID, req *OverrideRequest) error {
	tid := ctxkit.MustTenantID(ctx)
	if s.app.Tenants.IsPlatform(tid) {
		return errs.Biz("平台租户请直接修改全局参数")
	}
	var cfg model.SysConfig
	if err := db.From(ctx).First(&cfg, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("参数")
		}
		return err
	}
	if !cfg.Overridable {
		return errs.Biz("该参数不允许租户覆盖")
	}
	if err := configsvc.ValidateValue(cfg.ValueType, req.Value); err != nil {
		return err
	}
	uid := ctxkit.UserID(ctx)
	val := req.Value
	rec := &model.TenantConfig{
		ConfigKey:   cfg.ConfigKey,
		ConfigValue: &val,
		UpdatedBy:   uid,
	}
	err := db.From(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "tenant_id"}, {Name: "config_key"}},
		DoUpdates: clause.Assignments(map[string]any{
			"config_value": req.Value,
			"updated_by":   uid,
			"updated_at":   time.Now().UTC(),
		}),
	}).Create(rec).Error
	if err != nil {
		return err
	}
	s.app.Configs.BumpTenant(ctx, tid)
	return nil
}

func (s *Service) ResetOverride(ctx context.Context, id types.ID) error {
	tid := ctxkit.MustTenantID(ctx)
	if s.app.Tenants.IsPlatform(tid) {
		return errs.Biz("平台租户无覆盖项可重置")
	}
	var cfg model.SysConfig
	if err := db.From(ctx).First(&cfg, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("参数")
		}
		return err
	}
	if !cfg.Overridable {
		return errs.Biz("该参数不允许租户覆盖")
	}
	if err := db.From(ctx).Where("config_key = ?", cfg.ConfigKey).Delete(&model.TenantConfig{}).Error; err != nil {
		return err
	}
	s.app.Configs.BumpTenant(ctx, tid)
	return nil
}

func (s *Service) checkKeyUnique(ctx context.Context, key string, exceptID types.ID) error {
	var n int64
	tx := db.From(ctx).Model(&model.SysConfig{}).Where("config_key = ?", key)
	if exceptID != 0 {
		tx = tx.Where("id <> ?", exceptID)
	}
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Conflict("参数键 %s 已存在", key)
	}
	return nil
}

// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) List(c *gin.Context) {
	q, ok := httpx.PageQuery[ListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.List(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) Create(c *gin.Context) {
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Update(c.Request.Context(), id, req))
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Delete(c.Request.Context(), id))
}

func (h *Handler) SetOverride(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[OverrideRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.SetOverride(c.Request.Context(), id, req))
}

func (h *Handler) ResetOverride(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.ResetOverride(c.Request.Context(), id))
}
