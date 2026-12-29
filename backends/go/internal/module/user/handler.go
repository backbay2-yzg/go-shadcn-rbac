package user

import (
	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/validate"
)

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) List(c *gin.Context) {
	var q ListQuery
	if err := validate.BindQuery(c, &q); err != nil {
		resp.Fail(c, err)
		return
	}
	q.Normalize()
	items, total, err := h.svc.List(c.Request.Context(), &q)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.PageOf(c, items, total, q.Page, q.PageSize)
}

func (h *Handler) Get(c *gin.Context) {
	id, err := httpx.PathID(c)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, out)
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	id, err := h.svc.Create(c.Request.Context(), &req)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.Created(c, id)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := httpx.PathID(c)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	var req UpdateRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	if err := h.svc.Update(c.Request.Context(), id, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := httpx.PathID(c)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}

func (h *Handler) ResetPassword(c *gin.Context) {
	id, err := httpx.PathID(c)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	var req ResetPasswordRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), id, req.Password); err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}

func (h *Handler) UpdateStatus(c *gin.Context) {
	id, err := httpx.PathID(c)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	var req StatusRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	if err := h.svc.UpdateStatus(c.Request.Context(), id, req.Status); err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}
