package errs

import (
	"errors"
	"fmt"
	"net/http"
)

// FieldError 字段级校验错误。
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error 业务错误：HTTP 状态码 + 5 位业务码（HHHNN）+ 提示信息。
type Error struct {
	HTTP    int
	Code    int
	Message string
	Fields  []FieldError
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%d %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%d %s", e.Code, e.Message)
}

// Summary 返回不含内部 cause 的安全摘要（用于审计与 API 日志，防止泄露内部细节）。
func (e *Error) Summary() string {
	return fmt.Sprintf("%d %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// Is 按业务码比较，便于 errors.Is(err, errs.ErrNotFound)。
func (e *Error) Is(target error) bool {
	var t *Error
	if errors.As(target, &t) {
		return t.Code == e.Code
	}
	return false
}

// WithMsg 复制错误并替换提示信息。
func (e *Error) WithMsg(format string, args ...any) *Error {
	c := *e
	c.Message = fmt.Sprintf(format, args...)
	return &c
}

// Wrap 复制错误并附加内部原因（不会返回给前端）。
func (e *Error) Wrap(err error) *Error {
	c := *e
	c.cause = err
	return &c
}

func New(httpStatus, code int, msg string) *Error {
	return &Error{HTTP: httpStatus, Code: code, Message: msg}
}

// 预定义错误码（与 contracts/openapi.yaml 中 x-error-codes 一致）。
var (
	ErrValidation       = New(http.StatusBadRequest, 40000, "参数校验失败")
	ErrBusiness         = New(http.StatusBadRequest, 40001, "操作失败")
	ErrUnauthorized     = New(http.StatusUnauthorized, 40100, "未登录或令牌无效")
	ErrTokenExpired     = New(http.StatusUnauthorized, 40101, "访问令牌已过期")
	ErrSessionInvalid   = New(http.StatusUnauthorized, 40102, "登录状态已失效，请重新登录")
	ErrBadCredentials         = New(http.StatusUnauthorized, 40103, "租户、账号或密码错误")
	ErrInvalidCaptcha         = New(http.StatusUnauthorized, 40104, "验证码错误或已过期")
	ErrMFARequired            = New(http.StatusUnauthorized, 40105, "需要多因素认证（MFA）")
	ErrForbidden              = New(http.StatusForbidden, 40300, "无权限访问")
	ErrTenantDisabled         = New(http.StatusForbidden, 40301, "租户已停用或已过期")
	ErrUserDisabled           = New(http.StatusForbidden, 40302, "账号已停用")
	ErrPasswordChangeRequired = New(http.StatusForbidden, 40303, "需先修改密码后方可继续操作")
	ErrMFASetupRequired       = New(http.StatusForbidden, 40304, "当前角色要求开启多因素认证（MFA），请先前往个人中心完成绑定")
	ErrDemoMode               = New(http.StatusForbidden, 40305, "演示模式已开启，禁止修改或删除数据")
	ErrNotFound               = New(http.StatusNotFound, 40400, "资源不存在")
	ErrConflict         = New(http.StatusConflict, 40900, "数据已存在")
	ErrTooManyRequests  = New(http.StatusTooManyRequests, 42900, "请求过于频繁，请稍后再试")
	ErrInternal         = New(http.StatusInternalServerError, 50000, "服务器内部错误")
)

// Validation 构造带字段错误的参数校验错误。
func Validation(fields ...FieldError) *Error {
	c := *ErrValidation
	c.Fields = fields
	return &c
}

// Biz 业务规则错误（40001）。
func Biz(format string, args ...any) *Error { return ErrBusiness.WithMsg(format, args...) }

// NotFound 资源不存在（40400）。
func NotFound(what string) *Error { return ErrNotFound.WithMsg("%s不存在", what) }

// Conflict 数据冲突（40900）。
func Conflict(format string, args ...any) *Error { return ErrConflict.WithMsg(format, args...) }

// From 将任意错误转换为 *Error；非业务错误统一视为 50000。
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return ErrInternal.Wrap(err)
}
