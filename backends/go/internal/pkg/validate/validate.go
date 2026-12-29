package validate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"rbac/server/internal/pkg/errs"
)

// Setup 让校验错误使用 json / form 标签名作为字段名。
func Setup() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		v.RegisterTagNameFunc(func(f reflect.StructField) string {
			for _, tag := range []string{"json", "form", "uri"} {
				name := strings.SplitN(f.Tag.Get(tag), ",", 2)[0]
				if name != "" && name != "-" {
					return name
				}
			}
			return f.Name
		})
	}
}

// BindJSON 绑定 JSON 请求体，失败时返回 40000 及字段错误。
func BindJSON(c *gin.Context, dst any) error {
	if err := c.ShouldBindJSON(dst); err != nil {
		return translate(err)
	}
	return nil
}

// BindQuery 绑定查询参数。
func BindQuery(c *gin.Context, dst any) error {
	if err := c.ShouldBindQuery(dst); err != nil {
		return translate(err)
	}
	return nil
}

func translate(err error) error {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		fields := make([]errs.FieldError, 0, len(ve))
		for _, fe := range ve {
			fields = append(fields, errs.FieldError{Field: fieldPath(fe), Message: message(fe)})
		}
		return errs.Validation(fields...)
	}
	var ute *json.UnmarshalTypeError
	if errors.As(err, &ute) {
		return errs.Validation(errs.FieldError{Field: ute.Field, Message: "类型错误"})
	}
	if errors.Is(err, io.EOF) {
		return errs.ErrValidation.WithMsg("请求体不能为空")
	}
	return errs.ErrValidation.WithMsg("请求格式错误").Wrap(err)
}

// fieldPath 去掉顶层结构体名，如 UserCreate.username -> username。
func fieldPath(fe validator.FieldError) string {
	ns := fe.Namespace()
	if i := strings.Index(ns, "."); i >= 0 {
		return ns[i+1:]
	}
	return fe.Field()
}

func message(fe validator.FieldError) string {
	p := fe.Param()
	isString := fe.Kind() == reflect.String
	switch fe.Tag() {
	case "required":
		return "不能为空"
	case "min":
		if isString {
			return fmt.Sprintf("长度不能少于 %s", p)
		}
		return fmt.Sprintf("不能小于 %s", p)
	case "max":
		if isString {
			return fmt.Sprintf("长度不能超过 %s", p)
		}
		return fmt.Sprintf("不能大于 %s", p)
	case "oneof":
		return fmt.Sprintf("必须是 [%s] 之一", p)
	case "email":
		return "邮箱格式不正确"
	case "gte":
		return fmt.Sprintf("不能小于 %s", p)
	case "lte":
		return fmt.Sprintf("不能大于 %s", p)
	case "code":
		return "只能以字母开头，包含字母、数字、下划线"
	case "lowercode":
		return "只能以小写字母开头，包含小写字母、数字、下划线"
	case "slug":
		return "只能以小写字母开头，包含小写字母、数字、中划线"
	default:
		return "格式不正确"
	}
}

// RegisterCustom 注册自定义校验规则。
func RegisterCustom() {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return
	}
	_ = v.RegisterValidation("code", func(fl validator.FieldLevel) bool {
		return matchCode(fl.Field().String(), false)
	})
	_ = v.RegisterValidation("lowercode", func(fl validator.FieldLevel) bool {
		return matchCode(fl.Field().String(), true)
	})
	_ = v.RegisterValidation("slug", func(fl validator.FieldLevel) bool {
		s := fl.Field().String()
		if s == "" {
			return true
		}
		if s[0] < 'a' || s[0] > 'z' {
			return false
		}
		for _, r := range s {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
		return true
	})
}

func matchCode(s string, lower bool) bool {
	if s == "" {
		return true
	}
	isLetter := func(r rune) bool {
		if lower {
			return r >= 'a' && r <= 'z'
		}
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	}
	for i, r := range s {
		if i == 0 && !isLetter(r) {
			return false
		}
		if !(isLetter(r) || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}
