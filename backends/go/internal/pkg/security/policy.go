package security

import (
	"fmt"
	"time"
	"unicode"
)

const maxBcryptPasswordBytes = 72

// PasswordPolicy 运行时密码策略（由 configsvc 参数组装）。
type PasswordPolicy struct {
	MinLength         int
	RequireComplexity bool
	MaxAgeDays        int
	HistoryCount      int
}

// ValidatePassword 按策略校验明文密码，失败返回中文提示（由 resp/i18n 自动本地化）。
func ValidatePassword(pw string, p PasswordPolicy) string {
	minLen := p.MinLength
	if minLen < 6 {
		minLen = 6
	}
	if len([]rune(pw)) < minLen {
		return fmt.Sprintf("密码长度不能少于 %d 位", minLen)
	}
	if len(pw) > maxBcryptPasswordBytes {
		return "密码字节长度不能超过 72 字节"
	}
	if p.RequireComplexity {
		var hasUpper, hasLower, hasDigit bool
		for _, r := range pw {
			switch {
			case unicode.IsUpper(r):
				hasUpper = true
			case unicode.IsLower(r):
				hasLower = true
			case unicode.IsDigit(r):
				hasDigit = true
			}
		}
		if !hasUpper || !hasLower || !hasDigit {
			return "密码必须同时包含大写字母、小写字母和数字"
		}
	}
	return ""
}

// NeedsPasswordChange 判断用户是否必须修改密码（管理员重置或超过有效期）。
// 当 maxAgeDays > 0 且 pwdChangedAt 为空（历史/种子账号从未改密）时视为已过期。
func NeedsPasswordChange(mustChange bool, pwdChangedAt *time.Time, maxAgeDays int, now time.Time) bool {
	if mustChange {
		return true
	}
	if maxAgeDays > 0 {
		if pwdChangedAt == nil {
			return true
		}
		expireAt := pwdChangedAt.UTC().AddDate(0, 0, maxAgeDays)
		if !now.UTC().Before(expireAt) {
			return true
		}
	}
	return false
}
