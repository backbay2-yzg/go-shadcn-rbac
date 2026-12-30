package strx

import "unicode/utf8"

// TruncateUTF8 按字节上限安全截断字符串，保证不会切碎多字节 UTF-8 字符。
func TruncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	n := 0
	for i := 0; i < len(s); {
		_, size := utf8.DecodeRuneInString(s[i:])
		if i+size > maxBytes {
			break
		}
		i += size
		n = i
	}
	return s[:n]
}
