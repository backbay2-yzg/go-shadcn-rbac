package validate

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/i18n"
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

// BindJSON 绑定 JSON 请求体，失败时返回 40000 及本地化字段错误。
func BindJSON(c *gin.Context, dst any) error {
	if err := c.ShouldBindJSON(dst); err != nil {
		return translate(err, ctxkit.Locale(c.Request.Context()))
	}
	return nil
}

// BindQuery 绑定查询参数，失败时返回 40000 及本地化字段错误。
func BindQuery(c *gin.Context, dst any) error {
	if err := c.ShouldBindQuery(dst); err != nil {
		return translate(err, ctxkit.Locale(c.Request.Context()))
	}
	return nil
}

func translate(err error, locale string) error {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		fields := make([]errs.FieldError, 0, len(ve))
		for _, fe := range ve {
			fields = append(fields, errs.FieldError{
				Field:   fieldPath(fe),
				Message: i18n.TranslateValidation(locale, fe.Tag(), fe.Param(), fe.Kind() == reflect.String),
			})
		}
		return errs.Validation(fields...)
	}
	var ute *json.UnmarshalTypeError
	if errors.As(err, &ute) {
		return errs.Validation(errs.FieldError{Field: ute.Field, Message: i18n.TranslateMessage(locale, "类型错误")})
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
	_ = v.RegisterValidation("phone", func(fl validator.FieldLevel) bool {
		return matchInternationalPhone(fl.Field().String())
	})
	_ = v.RegisterValidation("locale", func(fl validator.FieldLevel) bool {
		s := strings.TrimSpace(fl.Field().String())
		return s == "" || i18n.IsSupported(s)
	})
}

// IsValidPhone 宽松国际电话号码校验（支持 E.164 与常见国家区号/分隔符，不写死中国大陆号段；空串返回 false）。
func IsValidPhone(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 6 || len(s) > 32 {
		return false
	}
	digits := 0
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+':
			if i != 0 {
				return false
			}
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
		default:
			return false
		}
	}
	return digits >= 6 && digits <= 20
}

// matchInternationalPhone 供 validator "phone" 标签使用（允许空串由 required 单独控制）。
func matchInternationalPhone(s string) bool {
	if strings.TrimSpace(s) == "" {
		return true
	}
	return IsValidPhone(s)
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
