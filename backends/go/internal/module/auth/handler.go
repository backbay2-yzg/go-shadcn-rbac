package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/service/perm"
)

const maxAvatarBodyBytes = 21 << 20 // 20 MiB payload + multipart overhead

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

// Login POST /auth/login
func (h *Handler) Login(c *gin.Context) {
	req, ok := httpx.JSON[LoginRequest](c)
	if !ok {
		return
	}
	tokens, err := h.svc.Login(c.Request.Context(), req, c.ClientIP(), c.Request.UserAgent())
	httpx.Data(c, tokens, err)
}

// Refresh POST /auth/refresh
func (h *Handler) Refresh(c *gin.Context) {
	req, ok := httpx.JSON[RefreshRequest](c)
	if !ok {
		return
	}
	tokens, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	httpx.Data(c, tokens, err)
}

// Logout POST /auth/logout
func (h *Handler) Logout(c *gin.Context) {
	httpx.Done(c, h.svc.Logout(c.Request.Context()))
}

// Me GET /auth/me
func (h *Handler) Me(c *gin.Context) {
	ctx := c.Request.Context()
	out, err := h.svc.Me(ctx, perm.SnapshotFrom(ctx))
	httpx.Data(c, out, err)
}

// Menus GET /auth/menus
func (h *Handler) Menus(c *gin.Context) {
	ctx := c.Request.Context()
	out, err := h.svc.Menus(ctx, perm.SnapshotFrom(ctx))
	httpx.Data(c, out, err)
}

// UpdateProfile PUT /auth/profile
func (h *Handler) UpdateProfile(c *gin.Context) {
	req, ok := httpx.JSON[UpdateProfileRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateProfile(c.Request.Context(), req))
}

// ChangePassword PUT /auth/password
func (h *Handler) ChangePassword(c *gin.Context) {
	req, ok := httpx.JSON[ChangePasswordRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.ChangePassword(c.Request.Context(), req))
}

// VerifyPassword POST /auth/verify-password
func (h *Handler) VerifyPassword(c *gin.Context) {
	req, ok := httpx.JSON[VerifyPasswordRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.VerifyPassword(c.Request.Context(), req.Password))
}

// UploadAvatar POST /auth/me/avatar
func (h *Handler) UploadAvatar(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAvatarBodyBytes)
	fh, err := c.FormFile("file")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			resp.Fail(c, errs.Biz("文件大小超过限制"))
			return
		}
		resp.Fail(c, errs.Validation(errs.FieldError{Field: "file", Message: "不能为空"}))
		return
	}
	f, err := fh.Open()
	if err != nil {
		resp.Fail(c, err)
		return
	}
	defer f.Close()
	res, err := h.svc.UploadAvatar(c.Request.Context(), fh.Filename, f)
	httpx.Data(c, res, err)
}

// ListMySessions GET /auth/me/sessions
func (h *Handler) ListMySessions(c *gin.Context) {
	items, err := h.svc.ListMySessions(c.Request.Context())
	httpx.Data(c, items, err)
}

// RevokeMySession DELETE /auth/me/sessions/:id
func (h *Handler) RevokeMySession(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.RevokeMySession(c.Request.Context(), id))
}

// ListMyLoginLogs GET /auth/me/login-logs
func (h *Handler) ListMyLoginLogs(c *gin.Context) {
	q, ok := httpx.PageQuery[MyLoginLogQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListMyLoginLogs(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}
