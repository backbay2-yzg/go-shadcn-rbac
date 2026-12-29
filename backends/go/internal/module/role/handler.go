package role

import (
	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/httpx"
)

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
	out, err := h.svc.Options(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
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

func (h *Handler) GetPermissions(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.GetPermissions(c.Request.Context(), id)
	httpx.Data(c, out, err)
}

func (h *Handler) UpdatePermissions(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[PermissionsRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdatePermissions(c.Request.Context(), id, req.PermissionIDs))
}

func (h *Handler) GetDataScope(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.GetDataScope(c.Request.Context(), id)
	httpx.Data(c, out, err)
}

func (h *Handler) UpdateDataScope(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[DataScopeDTO](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateDataScope(c.Request.Context(), id, req))
}
