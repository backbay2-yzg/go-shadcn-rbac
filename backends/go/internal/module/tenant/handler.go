package tenant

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

func (h *Handler) Get(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	httpx.Data(c, out, err)
}

func (h *Handler) Create(c *gin.Context) {
	req, ok := httpx.JSON[CreateRequest](c)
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
	req, ok := httpx.JSON[UpdateRequest](c)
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

func (h *Handler) Impersonate(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.Impersonate(c.Request.Context(), id, c.ClientIP(), c.Request.UserAgent())
	httpx.Data(c, out, err)
}

func (h *Handler) ListPackages(c *gin.Context) {
	q, ok := httpx.PageQuery[PackageListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListPackages(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) GetPackage(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.GetPackage(c.Request.Context(), id)
	httpx.Data(c, out, err)
}

func (h *Handler) PackageOptions(c *gin.Context) {
	out, err := h.svc.PackageOptions(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) CreatePackage(c *gin.Context) {
	req, ok := httpx.JSON[PackageSaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.CreatePackage(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) UpdatePackage(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[PackageSaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdatePackage(c.Request.Context(), id, req))
}

func (h *Handler) DeletePackage(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DeletePackage(c.Request.Context(), id))
}
