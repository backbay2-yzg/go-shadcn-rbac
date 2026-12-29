package public

import (
	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/resp"
)

type Handler struct{ app *app.App }

func NewHandler(a *app.App) *Handler { return &Handler{app: a} }

// Health GET /health
func (h *Handler) Health(c *gin.Context) { resp.OK(c, nil) }

type publicConfig struct {
	AppName       string `json:"appName"`
	Version       string `json:"version"`
	TenantEnabled bool   `json:"tenantEnabled"`
}

// Config GET /public/config
func (h *Handler) Config(c *gin.Context) {
	resp.OK(c, publicConfig{
		AppName:       h.app.Cfg.App.Name,
		Version:       h.app.Cfg.App.Version,
		TenantEnabled: h.app.Tenants.Enabled(),
	})
}

// ResolveTenant GET /public/tenant/resolve?host=&code=
func (h *Handler) ResolveTenant(c *gin.Context) {
	r, err := h.app.Tenants.Resolve(c.Request.Context(), c.Query("host"), c.Query("code"))
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, r)
}
