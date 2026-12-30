package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ID 雪花 ID。数据库中为 BIGINT，JSON 中为字符串（避免 JS 精度丢失）。
// 反序列化同时兼容字符串与数字，空字符串视为 0。
type ID int64

func (id ID) Int64() int64    { return int64(id) }
func (id ID) String() string  { return strconv.FormatInt(int64(id), 10) }
func (id ID) IsZero() bool    { return id == 0 }

func (id ID) MarshalJSON() ([]byte, error) {
	return []byte(`"` + id.String() + `"`), nil
}

func (id *ID) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*id = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	if s == "" {
		*id = 0
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return fmt.Errorf("invalid id %q", s)
	}
	*id = ID(v)
	return nil
}

// UnmarshalText 支持 query / path 参数绑定。
func (id *ID) UnmarshalText(b []byte) error {
	return id.UnmarshalJSON(b)
}

func (id ID) Value() (driver.Value, error) { return int64(id), nil }

func (id *ID) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*id = 0
	case int64:
		*id = ID(v)
	case int32:
		*id = ID(v)
	case []byte:
		n, err := strconv.ParseInt(string(v), 10, 64)
		if err != nil {
			return err
		}
		*id = ID(n)
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return err
		}
		*id = ID(n)
	default:
		return fmt.Errorf("cannot scan %T into ID", src)
	}
	return nil
}

// ParseID 解析字符串 ID。
func ParseID(s string) (ID, error) {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("invalid id %q", s)
	}
	return ID(v), nil
}

// IDs ID 切片辅助。
type IDs []ID

func (s IDs) Int64s() []int64 {
	out := make([]int64, len(s))
	for i, v := range s {
		out[i] = int64(v)
	}
	return out
}

// Unique 去重并去掉 0。
func Unique(ids []ID) []ID {
	seen := make(map[ID]struct{}, len(ids))
	out := make([]ID, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

var _ json.Marshaler = ID(0)
