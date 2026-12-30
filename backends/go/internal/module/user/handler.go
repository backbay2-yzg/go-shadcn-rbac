package user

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

func (h *Handler) ResetPassword(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[ResetPasswordRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.ResetPassword(c.Request.Context(), id, req.Password))
}

func (h *Handler) UpdateStatus(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[StatusRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateStatus(c.Request.Context(), id, req.Status))
}

func (h *Handler) Unlock(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Unlock(c.Request.Context(), id))
}
