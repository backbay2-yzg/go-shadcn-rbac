package permission

import (
	"context"
	"errors"
	"net/url"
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
	ParentID     types.ID `json:"parentId"`
	Type         string   `json:"type" binding:"required,oneof=dir menu button link"`
	Title        string   `json:"title" binding:"required,max=64"`
	I18nKey      string   `json:"i18nKey" binding:"max=128"`
	Code         string   `json:"code" binding:"max=128"`
	Path         string   `json:"path" binding:"max=255"`
	Icon         string   `json:"icon" binding:"max=64"`
	Sort         int      `json:"sort"`
	Visible      *bool    `json:"visible"`
	KeepAlive    *bool    `json:"keepAlive"`
	PlatformOnly bool     `json:"platformOnly"`
	Feature      string   `json:"feature" binding:"max=32"`
	Status       int16    `json:"status" binding:"required,oneof=1 2"`
}

type PermissionDTO struct {
	ID           types.ID         `json:"id"`
	ParentID     types.ID         `json:"parentId"`
	Type         string           `json:"type"`
	Title        string           `json:"title"`
	I18nKey      string           `json:"i18nKey"`
	Code         string           `json:"code"`
	Path         string           `json:"path"`
	Icon         string           `json:"icon"`
	Sort         int              `json:"sort"`
	Visible      bool             `json:"visible"`
	KeepAlive    bool             `json:"keepAlive"`
	PlatformOnly bool             `json:"platformOnly"`
	Feature      string           `json:"feature"`
	Status       int16            `json:"status"`
	CreatedAt    time.Time        `json:"createdAt"`
	Children     []*PermissionDTO `json:"children"`
}

func (p *PermissionDTO) NodeID() types.ID          { return p.ID }
func (p *PermissionDTO) NodeParentID() types.ID    { return p.ParentID }
func (p *PermissionDTO) NodeSort() int             { return p.Sort }
func (p *PermissionDTO) AddChild(c *PermissionDTO) { p.Children = append(p.Children, c) }

func toDTO(p *model.Permission) *PermissionDTO {
	return &PermissionDTO{
		ID: p.ID, ParentID: p.ParentID, Type: p.Type, Title: p.Title, I18nKey: p.I18nKey, Code: p.Code, Path: p.Path, Icon: p.Icon,
		Sort: p.Sort, Visible: p.Visible, KeepAlive: p.KeepAlive, PlatformOnly: p.PlatformOnly, Feature: p.Feature,
		Status: p.Status, CreatedAt: p.CreatedAt, Children: []*PermissionDTO{},
	}
}

func toTree(perms []model.Permission) []*PermissionDTO {
	items := make([]*PermissionDTO, len(perms))
	for i := range perms {
		items[i] = toDTO(&perms[i])
	}
	return tree.Build(items)
}

// ---------------- Service ----------------

// Service 菜单与权限定义（全局表，仅平台租户可管理）。
type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) requirePlatform(ctx context.Context) error {
	if !s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx)) {
		return errs.ErrForbidden
	}
	return nil
}

func (s *Service) List(ctx context.Context, q *ListQuery) ([]*PermissionDTO, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return nil, err
	}
	var perms []model.Permission
	if err := db.From(ctx).Scopes(query.Like(q.Keyword, "title", "code", "path"), query.Eq("status", q.Status)).
		Order("sort, id").Find(&perms).Error; err != nil {
		return nil, err
	}
	return toTree(perms), nil
}

// Options 当前租户可分配的权限树（受套餐限制，递归裁剪无子项的空目录）。
func (s *Service) Options(ctx context.Context) ([]*PermissionDTO, error) {
	perms, err := s.app.Perm.VisiblePermissions(ctx, ctxkit.MustTenantID(ctx))
	if err != nil {
		return nil, err
	}
	return tree.PruneEmptyDirs(
		toTree(perms),
		func(n *PermissionDTO) bool { return n.Type == model.PermDir },
		func(n *PermissionDTO) []*PermissionDTO { return n.Children },
		func(n *PermissionDTO, c []*PermissionDTO) { n.Children = c },
	), nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return 0, err
	}
	if err := s.validate(ctx, 0, req); err != nil {
		return 0, err
	}
	p := &model.Permission{}
	apply(p, req)
	if err := db.From(ctx).Create(p).Error; err != nil {
		return 0, err
	}
	if err := s.app.Perm.BumpAll(ctx); err != nil {
		return p.ID, err
	}
	return p.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	if err := s.requirePlatform(ctx); err != nil {
		return err
	}
	var p model.Permission
	if err := db.From(ctx).First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("菜单")
		}
		return err
	}
	if err := s.validate(ctx, id, req); err != nil {
		return err
	}
	if p.Type != req.Type {
		if err := s.validateChildrenForType(ctx, id, req.Type); err != nil {
			return err
		}
	}
	apply(&p, req)
	if err := db.From(ctx).Model(&model.Permission{}).Where("id = ?", id).Updates(map[string]any{
		"parent_id": p.ParentID, "type": p.Type, "title": p.Title, "i18n_key": p.I18nKey, "code": p.Code, "path": p.Path,
		"icon": p.Icon, "sort": p.Sort, "visible": p.Visible, "keep_alive": p.KeepAlive,
		"platform_only": p.PlatformOnly, "feature": p.Feature, "status": p.Status,
	}).Error; err != nil {
		return err
	}
	return s.app.Perm.BumpAll(ctx)
}

func (s *Service) validateChildrenForType(ctx context.Context, id types.ID, newType string) error {
	var childTypes []string
	if err := db.From(ctx).Model(&model.Permission{}).Where("parent_id = ?", id).Pluck("type", &childTypes).Error; err != nil {
		return err
	}
	if len(childTypes) == 0 {
		return nil
	}
	switch newType {
	case model.PermButton, model.PermLink:
		return errs.Validation(errs.FieldError{Field: "type", Message: "存在子节点，不能修改为按钮或外链"})
	case model.PermMenu:
		for _, ct := range childTypes {
			if ct != model.PermButton {
				return errs.Validation(errs.FieldError{Field: "type", Message: "存在非按钮类型的子节点，不能修改为菜单"})
			}
		}
	case model.PermDir:
		for _, ct := range childTypes {
			if ct == model.PermButton {
				return errs.Validation(errs.FieldError{Field: "type", Message: "存在按钮子节点，不能修改为目录"})
			}
		}
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	if err := s.requirePlatform(ctx); err != nil {
		return err
	}
	var n int64
	if err := db.From(ctx).Model(&model.Permission{}).Where("parent_id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Biz("存在子菜单，不能删除")
	}
	err := db.Tx(ctx, func(tx *gorm.DB) error {
		res := tx.Delete(&model.Permission{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound("菜单")
		}
		// 清理所有租户的角色授权（跨租户，平台操作）
		if err := tx.WithContext(ctxkit.SkipTenant(ctx)).Where("permission_id = ?", id).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		return tx.Where("permission_id = ?", id).Delete(&model.TenantPackagePermission{}).Error
	})
	if err != nil {
		return err
	}
	return s.app.Perm.BumpAll(ctx)
}

func apply(p *model.Permission, r *SaveRequest) {
	p.ParentID, p.Type, p.Title, p.I18nKey, p.Code, p.Path, p.Icon = r.ParentID, r.Type, r.Title, r.I18nKey, r.Code, r.Path, r.Icon
	p.Sort, p.PlatformOnly, p.Feature, p.Status = r.Sort, r.PlatformOnly, r.Feature, r.Status
	p.Visible = r.Visible == nil || *r.Visible
	p.KeepAlive = r.KeepAlive == nil || *r.KeepAlive
	if p.Type == model.PermButton {
		p.Path, p.Icon = "", ""
	}
}

func isValidLinkPath(raw string) bool {
	p := strings.TrimSpace(raw)
	if len(p) >= 7 && strings.EqualFold(p[:7], "iframe:") {
		p = strings.TrimSpace(p[7:])
	}
	u, err := url.Parse(p)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// validate 层级规则：dir/menu/link 的父级为根或目录；button 的父级为菜单。
func (s *Service) validate(ctx context.Context, id types.ID, r *SaveRequest) error {
	switch r.Type {
	case model.PermMenu:
		if strings.TrimSpace(r.Path) == "" {
			return errs.Validation(errs.FieldError{Field: "path", Message: "菜单与外链必须填写路径"})
		}
	case model.PermLink:
		if strings.TrimSpace(r.Path) == "" {
			return errs.Validation(errs.FieldError{Field: "path", Message: "菜单与外链必须填写路径"})
		}
		if !isValidLinkPath(r.Path) {
			return errs.Validation(errs.FieldError{Field: "path", Message: "外链路径必须以 http://、https:// 或 iframe:http(s):// 开头"})
		}
	case model.PermButton:
		if r.Code == "" {
			return errs.Validation(errs.FieldError{Field: "code", Message: "按钮必须填写权限码"})
		}
	}
	if r.ParentID == 0 {
		if r.Type == model.PermButton {
			return errs.Validation(errs.FieldError{Field: "parentId", Message: "按钮必须挂在菜单下"})
		}
	} else {
		if r.ParentID == id {
			return errs.Validation(errs.FieldError{Field: "parentId", Message: "上级不能是自己"})
		}
		var parent model.Permission
		if err := db.From(ctx).First(&parent, r.ParentID).Error; err != nil {
			return errs.Validation(errs.FieldError{Field: "parentId", Message: "上级菜单不存在"})
		}
		ok := (r.Type == model.PermButton && parent.Type == model.PermMenu) ||
			(r.Type != model.PermButton && parent.Type == model.PermDir)
		if !ok {
			return errs.Validation(errs.FieldError{Field: "parentId", Message: "上级类型不合法：目录/菜单/外链只能挂在目录下，按钮只能挂在菜单下"})
		}
		if id != 0 {
			// 防止把节点移动到自己的子孙下面
			for cur := parent; cur.ParentID != 0; {
				if cur.ParentID == id {
					return errs.Validation(errs.FieldError{Field: "parentId", Message: "不能移动到自己的下级"})
				}
				if err := db.From(ctx).First(&cur, cur.ParentID).Error; err != nil {
					break
				}
			}
		}
	}
	if r.Code != "" {
		var n int64
		tx := db.From(ctx).Model(&model.Permission{}).Where("code = ?", r.Code)
		if id != 0 {
			tx = tx.Where("id <> ?", id)
		}
		if err := tx.Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return errs.Conflict("权限码 %s 已存在", r.Code)
		}
	}
	return nil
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
