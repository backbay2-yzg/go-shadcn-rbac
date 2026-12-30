package security

import "strings"

// MaskPhone 脱敏手机号（兼容国际 E.164 与本地号码格式）。
func MaskPhone(phone string) string {
	s := strings.TrimSpace(phone)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	n := len(runes)
	if n <= 4 {
		return strings.Repeat("*", n)
	}
	if n <= 7 {
		return string(runes[:2]) + strings.Repeat("*", n-3) + string(runes[n-1:])
	}
	prefix := 3
	if runes[0] == '+' && n > 8 {
		prefix = 4
	}
	return string(runes[:prefix]) + "****" + string(runes[n-4:])
}

// MaskEmail 脱敏邮箱（保留首字符与域名）。
func MaskEmail(email string) string {
	s := strings.TrimSpace(email)
	if s == "" {
		return ""
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 {
		return "***"
	}
	local := []rune(s[:at])
	domain := s[at:]
	if len(local) == 1 {
		return "*" + domain
	}
	return string(local[:1]) + "***" + domain
}
