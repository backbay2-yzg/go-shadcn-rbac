package public

import (
	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

// Health GET /health
func (h *Handler) Health(c *gin.Context) { httpx.Done(c, nil) }

// Config GET /public/config?host=&code=
func (h *Handler) Config(c *gin.Context) {
	q, ok := httpx.Query[ConfigQuery](c)
	if !ok {
		return
	}
	out := h.svc.Config(c.Request.Context(), q.Host, q.Code, c.GetHeader("Authorization"))
	httpx.Data(c, out, nil)
}

// ResolveTenant GET /public/tenant/resolve?host=&code=
func (h *Handler) ResolveTenant(c *gin.Context) {
	q, ok := httpx.Query[ResolveTenantQuery](c)
	if !ok {
		return
	}
	r, err := h.svc.ResolveTenant(c.Request.Context(), q.Host, q.Code)
	httpx.Data(c, r, err)
}

// Captcha GET /public/captcha
func (h *Handler) Captcha(c *gin.Context) {
	ch, err := h.svc.Captcha(c.Request.Context())
	httpx.Data(c, ch, err)
}
