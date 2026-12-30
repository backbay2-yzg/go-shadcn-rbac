package post

import (
	"context"
	"errors"
	"regexp"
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

var postCodeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{1,63}$`)

// ---------------- DTO ----------------

type ListQuery struct {
	query.PageQuery
	Keyword string `form:"keyword"`
	Status  int16  `form:"status" binding:"omitempty,oneof=1 2"`
}

type SaveRequest struct {
	Code   string `json:"code" binding:"required,min=2,max=64"`
	Name   string `json:"name" binding:"required,max=64"`
	Sort   int    `json:"sort"`
	Status int16  `json:"status" binding:"required,oneof=1 2"`
	Remark string `json:"remark" binding:"max=255"`
}

type PostDTO struct {
	ID        types.ID  `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Sort      int       `json:"sort"`
	Status    int16     `json:"status"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type OptionDTO struct {
	ID   types.ID `json:"id"`
	Code string   `json:"code"`
	Name string   `json:"name"`
}

// ---------------- Service ----------------

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func toDTO(p *model.Post) PostDTO {
	return PostDTO{
		ID: p.ID, Code: p.Code, Name: p.Name, Sort: p.Sort,
		Status: p.Status, Remark: p.Remark, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func (s *Service) List(ctx context.Context, q *ListQuery) ([]PostDTO, int64, error) {
	tx := db.From(ctx).Model(&model.Post{}).
		Scopes(query.Like(q.Keyword, "code", "name"), query.Eq("status", q.Status))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Post
	if err := tx.Order("sort, id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]PostDTO, len(rows))
	for i := range rows {
		out[i] = toDTO(&rows[i])
	}
	return out, total, nil
}

func (s *Service) Options(ctx context.Context) ([]OptionDTO, error) {
	var rows []model.Post
	if err := db.From(ctx).Where("status = ?", model.StatusEnabled).Order("sort, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OptionDTO, len(rows))
	for i, r := range rows {
		out[i] = OptionDTO{ID: r.ID, Code: r.Code, Name: r.Name}
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id types.ID) (*PostDTO, error) {
	var p model.Post
	if err := db.From(ctx).First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("岗位")
		}
		return nil, err
	}
	dto := toDTO(&p)
	return &dto, nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	code := strings.TrimSpace(req.Code)
	if !postCodeRe.MatchString(code) {
		return 0, errs.Validation(errs.FieldError{Field: "code", Message: "只能以字母开头，包含字母、数字、下划线或中划线"})
	}
	var dup int64
	if err := db.From(ctx).Model(&model.Post{}).Where("code = ?", code).Count(&dup).Error; err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, errs.Conflict("岗位编码 %s 已存在", code)
	}
	p := &model.Post{
		Code: code, Name: strings.TrimSpace(req.Name), Sort: req.Sort,
		Status: req.Status, Remark: strings.TrimSpace(req.Remark), CreatedBy: ctxkit.UserID(ctx),
	}
	if err := db.From(ctx).Create(p).Error; err != nil {
		return 0, err
	}
	return p.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	var existing model.Post
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("岗位")
		}
		return err
	}
	code := strings.TrimSpace(req.Code)
	if !postCodeRe.MatchString(code) {
		return errs.Validation(errs.FieldError{Field: "code", Message: "只能以字母开头，包含字母、数字、下划线或中划线"})
	}
	var dup int64
	if err := db.From(ctx).Model(&model.Post{}).Where("code = ? AND id <> ?", code, id).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return errs.Conflict("岗位编码 %s 已存在", code)
	}
	return db.From(ctx).Model(&model.Post{}).Where("id = ?", id).Updates(map[string]any{
		"code": code, "name": strings.TrimSpace(req.Name), "sort": req.Sort,
		"status": req.Status, "remark": strings.TrimSpace(req.Remark),
	}).Error
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	var existing model.Post
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("岗位")
		}
		return err
	}
	var used int64
	if err := db.From(ctx).Model(&model.UserPost{}).Where("post_id = ?", id).Count(&used).Error; err != nil {
		return err
	}
	if used > 0 {
		return errs.Biz("岗位已分配给 %d 个用户，不能删除", used)
	}
	return db.From(ctx).Delete(&model.Post{}, id).Error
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

func (h *Handler) Options(c *gin.Context) {
	items, err := h.svc.Options(c.Request.Context())
	httpx.Data(c, items, err)
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	dto, err := h.svc.Get(c.Request.Context(), id)
	httpx.Data(c, dto, err)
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
