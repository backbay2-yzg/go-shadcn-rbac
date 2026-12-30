package csvx

import (
	"bytes"
	"encoding/csv"
	"strings"
	"unicode"
)

// SafeCell 防止 CSV/Excel 公式注入：对以 =、+、-、@、\t、\r 开头
// （或前导空白后紧跟 =、+、-、@）的单元格添加前导单引号。
func SafeCell(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	trimmed := strings.TrimLeftFunc(s, unicode.IsSpace)
	if trimmed != "" {
		switch trimmed[0] {
		case '=', '+', '-', '@':
			return "'" + s
		}
	}
	return s
}

// Encode 将表头与数据行编码为带 UTF-8 BOM 的 CSV 字节流，并对所有数据单元格自动应用 SafeCell 防公式注入。
func Encode(headers []string, rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	if len(headers) > 0 {
		if err := w.Write(headers); err != nil {
			return nil, err
		}
	}
	var safe []string
	for _, row := range rows {
		if cap(safe) < len(row) {
			safe = make([]string, len(row))
		} else {
			safe = safe[:len(row)]
		}
		for i, cell := range row {
			safe[i] = SafeCell(cell)
		}
		if err := w.Write(safe); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
