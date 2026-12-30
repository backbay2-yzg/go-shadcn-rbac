package httpx

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/pkg/validate"
)

// PathID 解析路径参数 :id。
func PathID(c *gin.Context) (types.ID, error) {
	id, err := types.ParseID(c.Param("id"))
	if err != nil {
		return 0, errs.Validation(errs.FieldError{Field: "id", Message: "ID 格式不正确"})
	}
	return id, nil
}

// ID 解析路径参数 :id，失败时直接写出错误响应并返回 false。
func ID(c *gin.Context) (types.ID, bool) {
	id, err := PathID(c)
	if err != nil {
		resp.Fail(c, err)
		return 0, false
	}
	return id, true
}

// JSON 绑定并校验 JSON 请求体，失败时直接写出错误响应并返回 false。
func JSON[T any](c *gin.Context) (*T, bool) {
	var v T
	if err := validate.BindJSON(c, &v); err != nil {
		resp.Fail(c, err)
		return nil, false
	}
	return &v, true
}

// Query 绑定并校验查询参数，失败时直接写出错误响应并返回 false。
func Query[T any](c *gin.Context) (*T, bool) {
	var v T
	if err := validate.BindQuery(c, &v); err != nil {
		resp.Fail(c, err)
		return nil, false
	}
	return &v, true
}

// PageQuery 绑定分页查询参数（T 需内嵌 query.PageQuery）。
func PageQuery[T any, P interface {
	*T
	Normalize()
}](c *gin.Context) (*T, bool) {
	v, ok := Query[T](c)
	if !ok {
		return nil, false
	}
	P(v).Normalize()
	return v, true
}

// Done 根据 err 写出成功（data=null）或失败响应。
func Done(c *gin.Context, err error) {
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, nil)
}

// Data 根据 err 写出成功（带数据）或失败响应。
func Data(c *gin.Context, data any, err error) {
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.OK(c, data)
}

// Created 根据 err 写出创建成功或失败响应。
func Created(c *gin.Context, id types.ID, err error) {
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.Created(c, id)
}

// Page 根据 err 写出分页或失败响应。
func Page[T any](c *gin.Context, p query.PageQuery, items []T, total int64, err error) {
	if err != nil {
		resp.Fail(c, err)
		return
	}
	resp.PageOf(c, items, total, p.Page, p.PageSize)
}

// CSV 根据 err 写出 CSV 文件下载或统一失败响应。
func CSV(c *gin.Context, filename string, data []byte, err error) {
	if err != nil {
		resp.Fail(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}
