package router

import (
	"github.com/gin-gonic/gin"

	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/resp"
)

func middlewareNotFound(c *gin.Context) {
	resp.Fail(c, errs.ErrNotFound.WithMsg("接口不存在"))
}
