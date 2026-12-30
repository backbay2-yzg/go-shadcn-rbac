package dict

import (
	"context"
	"errors"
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
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

// ---------------- DTO ----------------

type TypeListQuery struct {
	query.PageQuery
	Keyword string `form:"keyword"`
}

type TypeSaveRequest struct {
	Code        string `json:"code" binding:"required,min=2,max=64,lowercode"`
	Name        string `json:"name" binding:"required,max=64"`
	Status      int16  `json:"status" binding:"required,oneof=1 2"`
	Overridable bool   `json:"overridable"`
	Remark      string `json:"remark" binding:"max=255"`
}

type TypeDTO struct {
	ID          types.ID  `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Status      int16     `json:"status"`
	Builtin     bool      `json:"builtin"`
	Overridable bool      `json:"overridable"`
	Inherited   bool      `json:"inherited"`
	Overridden  bool      `json:"overridden"`
	Remark      string    `json:"remark"`
	CreatedAt   time.Time `json:"createdAt"`
}

type DataListQuery struct {
	query.PageQuery
	TypeCode string `form:"typeCode" binding:"required"`
}

type DataSaveRequest struct {
	TypeCode string `json:"typeCode" binding:"required,max=64"`
	Label    string `json:"label" binding:"required,max=64"`
	I18nKey  string `json:"i18nKey" binding:"max=128"`
	Value    string `json:"value" binding:"required,max=64"`
	TagType  string `json:"tagType" binding:"max=32"`
	Sort     int    `json:"sort"`
	Status   int16  `json:"status" binding:"required,oneof=1 2"`
	Remark   string `json:"remark" binding:"max=255"`
}

type DataDTO struct {
	ID        types.ID  `json:"id"`
	TypeCode  string    `json:"typeCode"`
	Label     string    `json:"label"`
	I18nKey   string    `json:"i18nKey"`
	Value     string    `json:"value"`
	TagType   string    `json:"tagType"`
	Sort      int       `json:"sort"`
	Status    int16     `json:"status"`
	Inherited bool      `json:"inherited"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"createdAt"`
}

type OptionDTO struct {
	Label   string `json:"label"`
	I18nKey string `json:"i18nKey"`
	Value   string `json:"value"`
	TagType string `json:"tagType"`
}

// ---------------- Service ----------------

// Service 租户化字典（平台租户 1 作为默认/内置字典源，支持整字典原子克隆覆盖与平台兜底）。
type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) isPlatform(ctx context.Context) bool {
	return s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx))
}

func (s *Service) platformCtx(ctx context.Context) context.Context {
	return ctxkit.WithTenant(ctx, s.app.Tenants.DefaultID())
}

func toTypeDTO(r *model.DictType, inherited, overridden bool) TypeDTO {
	return TypeDTO{
		ID:          r.ID,
		Code:        r.Code,
		Name:        r.Name,
		Status:      r.Status,
		Builtin:     r.Builtin,
		Overridable: r.Overridable,
		Inherited:   inherited,
		Overridden:  overridden,
		Remark:      r.Remark,
		CreatedAt:   r.CreatedAt,
	}
}

func toDataDTO(r *model.DictData, inherited bool) DataDTO {
	return DataDTO{
		ID:        r.ID,
		TypeCode:  r.TypeCode,
		Label:     r.Label,
		I18nKey:   r.I18nKey,
		Value:     r.Value,
		TagType:   r.TagType,
		Sort:      r.Sort,
		Status:    r.Status,
		Inherited: inherited,
		Remark:    r.Remark,
		CreatedAt: r.CreatedAt,
	}
}

func (s *Service) ListTypes(ctx context.Context, q *TypeListQuery) ([]TypeDTO, int64, error) {
	if s.isPlatform(ctx) {
		tx := db.From(ctx).Model(&model.DictType{}).Scopes(query.Like(q.Keyword, "code", "name"))
		var total int64
		if err := tx.Count(&total).Error; err != nil {
			return nil, 0, err
		}
		var rows []model.DictType
		if err := tx.Order("id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
			return nil, 0, err
		}
		out := make([]TypeDTO, len(rows))
		for i := range rows {
			out[i] = toTypeDTO(&rows[i], false, false)
		}
		return out, total, nil
	}

	// 普通租户视图：合并本租户字典类型 + 未被本租户占用的平台启用字典类型
	var ownedCodesList []string
	if err := db.From(ctx).Model(&model.DictType{}).Pluck("code", &ownedCodesList).Error; err != nil {
		return nil, 0, err
	}
	ownedCodes := make(map[string]bool, len(ownedCodesList))
	for _, c := range ownedCodesList {
		ownedCodes[c] = true
	}

	pctx := s.platformCtx(ctx)
	var platActiveCodesList []string
	if err := db.From(pctx).Model(&model.DictType{}).
		Where("status = ?", model.StatusEnabled).Pluck("code", &platActiveCodesList).Error; err != nil {
		return nil, 0, err
	}
	platActiveCodes := make(map[string]bool, len(platActiveCodesList))
	for _, c := range platActiveCodesList {
		platActiveCodes[c] = true
	}

	var tenantRows []model.DictType
	if err := db.From(ctx).Model(&model.DictType{}).
		Scopes(query.Like(q.Keyword, "code", "name")).Find(&tenantRows).Error; err != nil {
		return nil, 0, err
	}
	var platRows []model.DictType
	if err := db.From(pctx).Model(&model.DictType{}).
		Where("status = ?", model.StatusEnabled).
		Scopes(query.Like(q.Keyword, "code", "name")).Find(&platRows).Error; err != nil {
		return nil, 0, err
	}

	merged := make([]TypeDTO, 0, len(tenantRows)+len(platRows))
	for i := range tenantRows {
		r := &tenantRows[i]
		merged = append(merged, toTypeDTO(r, false, platActiveCodes[r.Code]))
	}
	for i := range platRows {
		r := &platRows[i]
		if ownedCodes[r.Code] {
			continue
		}
		merged = append(merged, toTypeDTO(r, true, false))
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Code != merged[j].Code {
			return merged[i].Code < merged[j].Code
		}
		return merged[i].ID < merged[j].ID
	})

	total := int64(len(merged))
	pq := q.PageQuery
	pq.Normalize()
	start := pq.Offset()
	if start >= len(merged) {
		return []TypeDTO{}, total, nil
	}
	end := start + pq.PageSize
	if end > len(merged) {
		end = len(merged)
	}
	return merged[start:end], total, nil
}

func (s *Service) CreateType(ctx context.Context, req *TypeSaveRequest) (types.ID, error) {
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	if err := s.checkTypeCode(ctx, code, 0); err != nil {
		return 0, err
	}
	isPlat := s.isPlatform(ctx)
	if !isPlat {
		var plat model.DictType
		err := db.From(s.platformCtx(ctx)).Where("code = ?", code).First(&plat).Error
		if err == nil {
			if plat.Builtin || !plat.Overridable {
				return 0, errs.Biz("该系统字典不允许租户覆盖")
			}
			return 0, errs.Biz("该字典为平台可覆盖字典，请使用「自定义覆盖」克隆")
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, err
		}
	}
	overridable := isPlat && req.Overridable
	t := &model.DictType{
		Code:        code,
		Name:        name,
		Status:      req.Status,
		Builtin:     false,
		Overridable: overridable,
		Remark:      req.Remark,
	}
	if err := db.From(ctx).Create(t).Error; err != nil {
		return 0, err
	}
	return t.ID, nil
}

// OverrideType 普通租户在单事务内原子克隆平台可覆盖字典类型及全部启用字典项。
func (s *Service) OverrideType(ctx context.Context, platID types.ID) (types.ID, error) {
	if s.isPlatform(ctx) {
		return 0, errs.Biz("平台租户请直接修改字典")
	}
	pctx := s.platformCtx(ctx)
	var plat model.DictType
	if err := db.From(pctx).Where("id = ? AND status = ?", platID, model.StatusEnabled).First(&plat).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, errs.NotFound("字典类型")
		}
		return 0, err
	}
	if plat.Builtin || !plat.Overridable {
		return 0, errs.Biz("该字典不允许租户覆盖")
	}
	if err := s.checkTypeCode(ctx, plat.Code, 0); err != nil {
		return 0, errs.Conflict("字典编码 %s 已被当前租户覆盖", plat.Code)
	}
	var platItems []model.DictData
	if err := db.From(pctx).
		Where("type_code = ? AND status = ?", plat.Code, model.StatusEnabled).
		Order("sort, id").Find(&platItems).Error; err != nil {
		return 0, err
	}
	clonedType := &model.DictType{
		Code:        plat.Code,
		Name:        plat.Name,
		Status:      model.StatusEnabled,
		Builtin:     false,
		Overridable: false,
		Remark:      plat.Remark,
	}
	err := db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(clonedType).Error; err != nil {
			return err
		}
		for _, it := range platItems {
			row := &model.DictData{
				TypeCode: plat.Code,
				Label:    it.Label,
				I18nKey:  it.I18nKey,
				Value:    it.Value,
				TagType:  it.TagType,
				Sort:     it.Sort,
				Status:   it.Status,
				Remark:   it.Remark,
			}
			if err := tx.Create(row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return clonedType.ID, err
}

// UpdateType 修改类型；编码变化时同步更新当前租户字典数据。
func (s *Service) UpdateType(ctx context.Context, id types.ID, req *TypeSaveRequest) error {
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	var t model.DictType
	if err := db.From(ctx).First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("字典类型")
		}
		return err
	}
	isPlat := s.isPlatform(ctx)
	if isPlat {
		if t.Builtin && t.Code != code {
			return errs.Biz("内置字典不能修改编码")
		}
		if t.Builtin && req.Overridable {
			return errs.Biz("内置系统字典不允许开放租户覆盖")
		}
	} else {
		if t.Code != code {
			// 已覆盖平台字典不允许改编码，且新编码不可与平台已有编码冲突
			var platCnt int64
			if err := db.From(s.platformCtx(ctx)).Model(&model.DictType{}).Where("code = ?", t.Code).Count(&platCnt).Error; err != nil {
				return err
			}
			if platCnt > 0 {
				return errs.Biz("已覆盖的平台字典不能修改编码")
			}
			if err := db.From(s.platformCtx(ctx)).Model(&model.DictType{}).Where("code = ?", code).Count(&platCnt).Error; err != nil {
				return err
			}
			if platCnt > 0 {
				return errs.Conflict("字典编码 %s 与平台字典冲突", code)
			}
		}
	}
	if err := s.checkTypeCode(ctx, code, id); err != nil {
		return err
	}
	updates := map[string]any{
		"code":   code,
		"name":   name,
		"status": req.Status,
		"remark": req.Remark,
	}
	if isPlat {
		updates["overridable"] = req.Overridable
	}
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.DictType{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		if t.Code != code {
			return tx.Model(&model.DictData{}).Where("type_code = ?", t.Code).Update("type_code", code).Error
		}
		return nil
	})
}

func (s *Service) DeleteType(ctx context.Context, id types.ID) error {
	var t model.DictType
	if err := db.From(ctx).First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("字典类型")
		}
		return err
	}
	if t.Builtin {
		return errs.Biz("内置字典不能删除")
	}
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("type_code = ?", t.Code).Delete(&model.DictData{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.DictType{}, id).Error
	})
}

func (s *Service) ListData(ctx context.Context, q *DataListQuery) ([]DataDTO, int64, error) {
	typeCode := strings.TrimSpace(q.TypeCode)
	qctx := ctx
	inherited := false
	if !s.isPlatform(ctx) {
		var owned int64
		if err := db.From(ctx).Model(&model.DictType{}).Where("code = ?", typeCode).Count(&owned).Error; err != nil {
			return nil, 0, err
		}
		if owned == 0 {
			pctx := s.platformCtx(ctx)
			var platActive int64
			if err := db.From(pctx).Model(&model.DictType{}).
				Where("code = ? AND status = ?", typeCode, model.StatusEnabled).Count(&platActive).Error; err != nil {
				return nil, 0, err
			}
			if platActive == 0 {
				return []DataDTO{}, 0, nil
			}
			qctx = pctx
			inherited = true
		}
	}

	tx := db.From(qctx).Model(&model.DictData{}).Where("type_code = ?", typeCode)
	if inherited {
		tx = tx.Where("status = ?", model.StatusEnabled)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.DictData
	if err := tx.Order("sort, id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]DataDTO, len(rows))
	for i := range rows {
		out[i] = toDataDTO(&rows[i], inherited)
	}
	return out, total, nil
}

func (s *Service) CreateData(ctx context.Context, req *DataSaveRequest) (types.ID, error) {
	if err := s.checkData(ctx, req, 0); err != nil {
		return 0, err
	}
	d := &model.DictData{
		TypeCode: strings.TrimSpace(req.TypeCode),
		Label:    strings.TrimSpace(req.Label),
		I18nKey:  strings.TrimSpace(req.I18nKey),
		Value:    strings.TrimSpace(req.Value),
		TagType:  strings.TrimSpace(req.TagType),
		Sort:     req.Sort,
		Status:   req.Status,
		Remark:   req.Remark,
	}
	if err := db.From(ctx).Create(d).Error; err != nil {
		return 0, err
	}
	return d.ID, nil
}

func (s *Service) UpdateData(ctx context.Context, id types.ID, req *DataSaveRequest) error {
	var existing model.DictData
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("字典数据")
		}
		return err
	}
	if err := s.checkData(ctx, req, id); err != nil {
		return err
	}
	return db.From(ctx).Model(&model.DictData{}).Where("id = ?", id).Updates(map[string]any{
		"type_code": strings.TrimSpace(req.TypeCode),
		"label":     strings.TrimSpace(req.Label),
		"i18n_key":  strings.TrimSpace(req.I18nKey),
		"value":     strings.TrimSpace(req.Value),
		"tag_type":  strings.TrimSpace(req.TagType),
		"sort":      req.Sort,
		"status":    req.Status,
		"remark":    req.Remark,
	}).Error
}

func (s *Service) DeleteData(ctx context.Context, id types.ID) error {
	res := db.From(ctx).Delete(&model.DictData{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("字典数据")
	}
	return nil
}

// Options 启用的字典项：租户自有优先（已覆盖且停用返回空），未覆盖时回退平台租户 1。
func (s *Service) Options(ctx context.Context, typeCode string) ([]OptionDTO, error) {
	typeCode = strings.TrimSpace(typeCode)
	qctx := ctx
	var t model.DictType
	err := db.From(ctx).Where("code = ?", typeCode).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && !s.isPlatform(ctx) {
		qctx = s.platformCtx(ctx)
		err = db.From(qctx).Where("code = ?", typeCode).First(&t).Error
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return []OptionDTO{}, nil
		}
		return nil, err
	}
	if t.Status != model.StatusEnabled {
		return []OptionDTO{}, nil
	}
	var rows []model.DictData
	if err := db.From(qctx).Where("type_code = ? AND status = ?", typeCode, model.StatusEnabled).
		Order("sort, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OptionDTO, len(rows))
	for i, r := range rows {
		out[i] = OptionDTO{Label: r.Label, I18nKey: r.I18nKey, Value: r.Value, TagType: r.TagType}
	}
	return out, nil
}

func (s *Service) checkTypeCode(ctx context.Context, code string, exceptID types.ID) error {
	var n int64
	tx := db.From(ctx).Model(&model.DictType{}).Where("code = ?", code)
	if exceptID != 0 {
		tx = tx.Where("id <> ?", exceptID)
	}
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Conflict("字典编码 %s 已存在", code)
	}
	return nil
}

func (s *Service) checkData(ctx context.Context, req *DataSaveRequest, exceptID types.ID) error {
	typeCode := strings.TrimSpace(req.TypeCode)
	val := strings.TrimSpace(req.Value)
	var n int64
	if err := db.From(ctx).Model(&model.DictType{}).Where("code = ?", typeCode).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.Validation(errs.FieldError{Field: "typeCode", Message: "字典类型不存在或未由当前租户接管"})
	}
	tx := db.From(ctx).Model(&model.DictData{}).Where("type_code = ? AND value = ?", typeCode, val)
	if exceptID != 0 {
		tx = tx.Where("id <> ?", exceptID)
	}
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Conflict("字典值 %s 已存在", val)
	}
	return nil
}

// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) ListTypes(c *gin.Context) {
	q, ok := httpx.PageQuery[TypeListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListTypes(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) CreateType(c *gin.Context) {
	req, ok := httpx.JSON[TypeSaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.CreateType(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) UpdateType(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[TypeSaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateType(c.Request.Context(), id, req))
}

func (h *Handler) DeleteType(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DeleteType(c.Request.Context(), id))
}

func (h *Handler) OverrideType(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	newID, err := h.svc.OverrideType(c.Request.Context(), id)
	httpx.Created(c, newID, err)
}

func (h *Handler) ListData(c *gin.Context) {
	q, ok := httpx.PageQuery[DataListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListData(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) CreateData(c *gin.Context) {
	req, ok := httpx.JSON[DataSaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.CreateData(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) UpdateData(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[DataSaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateData(c.Request.Context(), id, req))
}

func (h *Handler) DeleteData(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DeleteData(c.Request.Context(), id))
}

func (h *Handler) Options(c *gin.Context) {
	out, err := h.svc.Options(c.Request.Context(), c.Param("typeCode"))
	httpx.Data(c, out, err)
}
