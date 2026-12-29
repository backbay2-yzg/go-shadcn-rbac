package auth

import (
	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/validate"
	"rbac/server/internal/service/perm"
)

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

// Login POST /auth/login
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	tokens, err := h.svc.Login(c.Request.Context(), &req, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, tokens)
}

// Refresh POST /auth/refresh
func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	tokens, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, tokens)
}

// Logout POST /auth/logout
func (h *Handler) Logout(c *gin.Context) {
	if err := h.svc.Logout(c.Request.Context()); err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}

// Me GET /auth/me
func (h *Handler) Me(c *gin.Context) {
	ctx := c.Request.Context()
	out, err := h.svc.Me(ctx, perm.SnapshotFrom(ctx))
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, out)
}

// Menus GET /auth/menus
func (h *Handler) Menus(c *gin.Context) {
	ctx := c.Request.Context()
	out, err := h.svc.Menus(ctx, perm.SnapshotFrom(ctx))
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, out)
}

// UpdateProfile PUT /auth/profile
func (h *Handler) UpdateProfile(c *gin.Context) {
	var req UpdateProfileRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	if err := h.svc.UpdateProfile(c.Request.Context(), &req); err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}

// ChangePassword PUT /auth/password
func (h *Handler) ChangePassword(c *gin.Context) {
	var req ChangePasswordRequest
	if err := validate.BindJSON(c, &req); err != nil {
		resp.Fail(c, err)
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), &req); err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}
