package dict

import (
	"context"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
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
	Code   string `json:"code" binding:"required,min=2,max=64,lowercode"`
	Name   string `json:"name" binding:"required,max=64"`
	Status int16  `json:"status" binding:"required,oneof=1 2"`
	Remark string `json:"remark" binding:"max=255"`
}

type TypeDTO struct {
	ID        types.ID  `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Status    int16     `json:"status"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"createdAt"`
}

type DataListQuery struct {
	query.PageQuery
	TypeCode string `form:"typeCode" binding:"required"`
}

type DataSaveRequest struct {
	TypeCode string `json:"typeCode" binding:"required,max=64"`
	Label    string `json:"label" binding:"required,max=64"`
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
	Value     string    `json:"value"`
	TagType   string    `json:"tagType"`
	Sort      int       `json:"sort"`
	Status    int16     `json:"status"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"createdAt"`
}

type OptionDTO struct {
	Label   string `json:"label"`
	Value   string `json:"value"`
	TagType string `json:"tagType"`
}

// ---------------- Service ----------------

// Service 字典（全局表，仅平台租户可维护，所有登录用户可读取选项）。
type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) ListTypes(ctx context.Context, q *TypeListQuery) ([]TypeDTO, int64, error) {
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
	for i, r := range rows {
		out[i] = TypeDTO{ID: r.ID, Code: r.Code, Name: r.Name, Status: r.Status, Remark: r.Remark, CreatedAt: r.CreatedAt}
	}
	return out, total, nil
}

func (s *Service) CreateType(ctx context.Context, req *TypeSaveRequest) (types.ID, error) {
	if err := s.checkTypeCode(ctx, req.Code, 0); err != nil {
		return 0, err
	}
	t := &model.DictType{Code: req.Code, Name: req.Name, Status: req.Status, Remark: req.Remark}
	if err := db.From(ctx).Create(t).Error; err != nil {
		return 0, err
	}
	return t.ID, nil
}

// UpdateType 修改类型；编码变化时同步更新字典数据。
func (s *Service) UpdateType(ctx context.Context, id types.ID, req *TypeSaveRequest) error {
	var t model.DictType
	if err := db.From(ctx).First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("字典类型")
		}
		return err
	}
	if err := s.checkTypeCode(ctx, req.Code, id); err != nil {
		return err
	}
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.DictType{}).Where("id = ?", id).Updates(map[string]any{
			"code": req.Code, "name": req.Name, "status": req.Status, "remark": req.Remark,
		}).Error; err != nil {
			return err
		}
		if t.Code != req.Code {
			return tx.Model(&model.DictData{}).Where("type_code = ?", t.Code).Update("type_code", req.Code).Error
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
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("type_code = ?", t.Code).Delete(&model.DictData{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.DictType{}, id).Error
	})
}

func (s *Service) ListData(ctx context.Context, q *DataListQuery) ([]DataDTO, int64, error) {
	tx := db.From(ctx).Model(&model.DictData{}).Where("type_code = ?", q.TypeCode)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.DictData
	if err := tx.Order("sort, id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]DataDTO, len(rows))
	for i, r := range rows {
		out[i] = DataDTO{ID: r.ID, TypeCode: r.TypeCode, Label: r.Label, Value: r.Value, TagType: r.TagType,
			Sort: r.Sort, Status: r.Status, Remark: r.Remark, CreatedAt: r.CreatedAt}
	}
	return out, total, nil
}

func (s *Service) CreateData(ctx context.Context, req *DataSaveRequest) (types.ID, error) {
	if err := s.checkData(ctx, req, 0); err != nil {
		return 0, err
	}
	d := &model.DictData{TypeCode: req.TypeCode, Label: req.Label, Value: req.Value, TagType: req.TagType,
		Sort: req.Sort, Status: req.Status, Remark: req.Remark}
	if err := db.From(ctx).Create(d).Error; err != nil {
		return 0, err
	}
	return d.ID, nil
}

func (s *Service) UpdateData(ctx context.Context, id types.ID, req *DataSaveRequest) error {
	if err := s.checkData(ctx, req, id); err != nil {
		return err
	}
	res := db.From(ctx).Model(&model.DictData{}).Where("id = ?", id).Updates(map[string]any{
		"type_code": req.TypeCode, "label": req.Label, "value": req.Value, "tag_type": req.TagType,
		"sort": req.Sort, "status": req.Status, "remark": req.Remark,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("字典数据")
	}
	return nil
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

// Options 启用的字典项（类型停用时返回空）。
func (s *Service) Options(ctx context.Context, typeCode string) ([]OptionDTO, error) {
	var t model.DictType
	if err := db.From(ctx).Where("code = ? AND status = ?", typeCode, model.StatusEnabled).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return []OptionDTO{}, nil
		}
		return nil, err
	}
	var rows []model.DictData
	if err := db.From(ctx).Where("type_code = ? AND status = ?", typeCode, model.StatusEnabled).
		Order("sort, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OptionDTO, len(rows))
	for i, r := range rows {
		out[i] = OptionDTO{Label: r.Label, Value: r.Value, TagType: r.TagType}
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
	var n int64
	if err := db.From(ctx).Model(&model.DictType{}).Where("code = ?", req.TypeCode).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.Validation(errs.FieldError{Field: "typeCode", Message: "字典类型不存在"})
	}
	tx := db.From(ctx).Model(&model.DictData{}).Where("type_code = ? AND value = ?", req.TypeCode, req.Value)
	if exceptID != 0 {
		tx = tx.Where("id <> ?", exceptID)
	}
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Conflict("字典值 %s 已存在", req.Value)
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
