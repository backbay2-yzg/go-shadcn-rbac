package resp

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/types"
)

// Body 统一响应体。
type Body struct {
	Code      int               `json:"code"`
	Message   string            `json:"message"`
	Data      any               `json:"data"`
	RequestID string            `json:"requestId"`
	Errors    []errs.FieldError `json:"errors,omitempty"`
}

// Page 分页数据。
type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

// IDResult 创建结果。
type IDResult struct {
	ID types.ID `json:"id"`
}

// ContextKeyBizCode 供审计中间件读取业务码。
const ContextKeyBizCode = "resp.bizCode"

// ContextKeyErrMsg 供审计中间件读取错误信息。
const ContextKeyErrMsg = "resp.errMsg"

// OK 成功响应。
func OK(c *gin.Context, data any) {
	c.Set(ContextKeyBizCode, 0)
	c.JSON(http.StatusOK, Body{Code: 0, Message: "ok", Data: data, RequestID: ctxkit.RequestID(c.Request.Context())})
}

// Created 创建成功，返回新 ID。
func Created(c *gin.Context, id types.ID) { OK(c, IDResult{ID: id}) }

// PageOf 分页响应。
func PageOf[T any](c *gin.Context, items []T, total int64, page, pageSize int) {
	if items == nil {
		items = []T{}
	}
	OK(c, Page[T]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

// Fail 失败响应；非业务错误记录日志并返回 50000（不暴露内部细节）。
func Fail(c *gin.Context, err error) {
	e := errs.From(err)
	rid := ctxkit.RequestID(c.Request.Context())
	if e.HTTP >= http.StatusInternalServerError {
		slog.ErrorContext(c.Request.Context(), "request failed", "requestId", rid, "path", c.FullPath(), "error", err)
	}
	c.Set(ContextKeyBizCode, e.Code)
	c.Set(ContextKeyErrMsg, e.Error())
	c.AbortWithStatusJSON(e.HTTP, Body{Code: e.Code, Message: e.Message, Data: nil, RequestID: rid, Errors: e.Fields})
}
