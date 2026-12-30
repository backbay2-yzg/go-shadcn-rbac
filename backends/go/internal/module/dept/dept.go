package dept

import (
	"context"
	"errors"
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
	"rbac/server/internal/pkg/tree"
	"rbac/server/internal/pkg/types"
)

// ---------------- DTO ----------------

type ListQuery struct {
	Keyword string `form:"keyword"`
	Status  int16  `form:"status" binding:"omitempty,oneof=1 2"`
}

type SaveRequest struct {
	ParentID types.ID `json:"parentId"`
	Name     string   `json:"name" binding:"required,max=64"`
	Sort     int      `json:"sort"`
	Leader   string   `json:"leader" binding:"max=64"`
	Phone    string   `json:"phone" binding:"omitempty,phone,max=32"`
	Email    string   `json:"email" binding:"omitempty,email,max=128"`
	Status   int16    `json:"status" binding:"required,oneof=1 2"`
}

type DeptDTO struct {
	ID        types.ID   `json:"id"`
	ParentID  types.ID   `json:"parentId"`
	Name      string     `json:"name"`
	Sort      int        `json:"sort"`
	Leader    string     `json:"leader"`
	Phone     string     `json:"phone"`
	Email     string     `json:"email"`
	Status    int16      `json:"status"`
	CreatedAt time.Time  `json:"createdAt"`
	Children  []*DeptDTO `json:"children"`
}

func (d *DeptDTO) NodeID() types.ID       { return d.ID }
func (d *DeptDTO) NodeParentID() types.ID { return d.ParentID }
func (d *DeptDTO) NodeSort() int          { return d.Sort }
func (d *DeptDTO) AddChild(c *DeptDTO)    { d.Children = append(d.Children, c) }

func toTree(depts []model.Dept) []*DeptDTO {
	items := make([]*DeptDTO, len(depts))
	for i, d := range depts {
		items[i] = &DeptDTO{ID: d.ID, ParentID: d.ParentID, Name: d.Name, Sort: d.Sort, Leader: d.Leader,
			Phone: d.Phone, Email: d.Email, Status: d.Status, CreatedAt: d.CreatedAt, Children: []*DeptDTO{}}
	}
	return tree.Build(items)
}

// ---------------- Service ----------------

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) List(ctx context.Context, q *ListQuery) ([]*DeptDTO, error) {
	var depts []model.Dept
	if err := db.From(ctx).Scopes(query.Like(q.Keyword, "name", "leader"), query.Eq("status", q.Status)).
		Order("sort, id").Find(&depts).Error; err != nil {
		return nil, err
	}
	return toTree(depts), nil
}

func hasActiveDeptAncestorChain(d model.Dept, byID map[types.ID]model.Dept) bool {
	seen := map[types.ID]struct{}{d.ID: {}}
	for cur := d.ParentID; cur != 0; {
		if _, dup := seen[cur]; dup {
			return false
		}
		seen[cur] = struct{}{}
		parent, ok := byID[cur]
		if !ok {
			return false
		}
		cur = parent.ParentID
	}
	return true
}

func (s *Service) Options(ctx context.Context) ([]*DeptDTO, error) {
	var depts []model.Dept
	if err := db.From(ctx).Where("status = ?", model.StatusEnabled).Order("sort, id").Find(&depts).Error; err != nil {
		return nil, err
	}
	byID := make(map[types.ID]model.Dept, len(depts))
	for _, d := range depts {
		byID[d.ID] = d
	}
	eligible := make([]model.Dept, 0, len(depts))
	for _, d := range depts {
		if hasActiveDeptAncestorChain(d, byID) {
			eligible = append(eligible, d)
		}
	}
	return toTree(eligible), nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	ancestors, err := s.ancestorsFor(ctx, req.ParentID)
	if err != nil {
		return 0, err
	}
	d := &model.Dept{ParentID: req.ParentID, Ancestors: ancestors, Name: req.Name, Sort: req.Sort,
		Leader: req.Leader, Phone: req.Phone, Email: req.Email, Status: req.Status, CreatedBy: ctxkit.UserID(ctx)}
	if err := db.From(ctx).Create(d).Error; err != nil {
		return 0, err
	}
	s.app.Perm.BumpCurrent(ctx)
	return d.ID, nil
}

// Update 修改部门；上级变化时同步更新所有下级的 ancestors。
func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	d, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if req.ParentID == id {
		return errs.Validation(errs.FieldError{Field: "parentId", Message: "上级不能是自己"})
	}
	newAncestors, err := s.ancestorsFor(ctx, req.ParentID)
	if err != nil {
		return err
	}
	selfPath := d.Ancestors + "," + d.ID.String()
	if strings.HasPrefix(newAncestors+",", selfPath+",") {
		return errs.Validation(errs.FieldError{Field: "parentId", Message: "不能移动到自己的下级"})
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.Dept{}).Where("id = ?", id).Updates(map[string]any{
			"parent_id": req.ParentID, "ancestors": newAncestors, "name": req.Name, "sort": req.Sort,
			"leader": req.Leader, "phone": req.Phone, "email": req.Email, "status": req.Status,
		}).Error; err != nil {
			return err
		}
		if newAncestors == d.Ancestors {
			return nil
		}
		var children []model.Dept
		if err := tx.Select("id", "ancestors").
			Where("ancestors = ? OR ancestors LIKE ?", selfPath, selfPath+",%").Find(&children).Error; err != nil {
			return err
		}
		newSelf := newAncestors + "," + d.ID.String()
		for _, c := range children {
			na := newSelf + strings.TrimPrefix(c.Ancestors, selfPath)
			if err := tx.Model(&model.Dept{}).Where("id = ?", c.ID).Update("ancestors", na).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	if _, err := s.load(ctx, id); err != nil {
		return err
	}
	var n int64
	if err := db.From(ctx).Model(&model.Dept{}).Where("parent_id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Biz("存在下级部门，不能删除")
	}
	if err := db.From(ctx).Model(&model.User{}).Where("dept_id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Biz("部门下存在用户，不能删除")
	}
	err := db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("dept_id = ?", id).Delete(&model.RoleDept{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Dept{}, id).Error
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) ancestorsFor(ctx context.Context, parentID types.ID) (string, error) {
	if parentID == 0 {
		return "0", nil
	}
	var p model.Dept
	if err := db.From(ctx).Select("id", "ancestors").First(&p, parentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", errs.Validation(errs.FieldError{Field: "parentId", Message: "上级部门不存在"})
		}
		return "", err
	}
	return p.Ancestors + "," + p.ID.String(), nil
}

func (s *Service) load(ctx context.Context, id types.ID) (*model.Dept, error) {
	var d model.Dept
	if err := db.From(ctx).First(&d, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("部门")
		}
		return nil, err
	}
	return &d, nil
}

// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) List(c *gin.Context) {
	q, ok := httpx.Query[ListQuery](c)
	if !ok {
		return
	}
	out, err := h.svc.List(c.Request.Context(), q)
	httpx.Data(c, out, err)
}

func (h *Handler) Options(c *gin.Context) {
	out, err := h.svc.Options(c.Request.Context())
	httpx.Data(c, out, err)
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
