package query

import (
	"strings"

	"gorm.io/gorm"
)

// PageQuery 通用分页参数。
type PageQuery struct {
	Page     int `form:"page"`
	PageSize int `form:"pageSize"`
}

// Normalize 规范化分页参数（默认 1 / 20，最大 200）。
func (p *PageQuery) Normalize() {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = 20
	}
	if p.PageSize > 200 {
		p.PageSize = 200
	}
}

// Offset 偏移量。
func (p PageQuery) Offset() int { return (p.Page - 1) * p.PageSize }

// Paginate 分页 Scope。
func Paginate(p PageQuery) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Offset(p.Offset()).Limit(p.PageSize)
	}
}

// Like 跨数据库的不区分大小写模糊查询（PostgreSQL 使用 ILIKE，MySQL 默认排序规则不区分大小写）。
// 多个列之间为 OR 关系。关键字为空时不追加条件。
func Like(keyword string, columns ...string) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		kw := strings.TrimSpace(keyword)
		if kw == "" || len(columns) == 0 {
			return db
		}
		op := "LIKE"
		if db.Dialector.Name() == "postgres" {
			op = "ILIKE"
		}
		pattern := "%" + escapeLike(kw) + "%"
		conds := make([]string, len(columns))
		args := make([]any, len(columns))
		for i, col := range columns {
			conds[i] = col + " " + op + " ?"
			args[i] = pattern
		}
		return db.Where("("+strings.Join(conds, " OR ")+")", args...)
	}
}

// Eq 值非零时追加等值条件。
func Eq[T comparable](column string, v T) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		var zero T
		if v == zero {
			return db
		}
		return db.Where(column+" = ?", v)
	}
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
