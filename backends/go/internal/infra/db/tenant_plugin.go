package db

import (
	"errors"
	"reflect"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"

	"rbac/server/internal/pkg/ctxkit"
)

// ErrTenantMissing 访问租户表但 context 中没有租户（默认拒绝，防止数据越界）。
var ErrTenantMissing = errors.New("tenant context missing for tenant-scoped model")

const tenantField = "TenantID"

// registerTenantCallbacks 对含 TenantID 字段的模型：
//   - 查询 / 更新 / 删除：自动追加 tenant_id = 当前租户
//   - 创建：自动填充 tenant_id = 当前租户
//   - 直接使用 db.Table("...")（Schema == nil 且 Table != ""）且未 SkipTenant 时默认失败关闭（ErrTenantMissing）。
//
// 使用 ctxkit.SkipTenant(ctx) 可关闭（仅限平台级跨租户操作）。
func registerTenantCallbacks(db *gorm.DB) error {
	cb := db.Callback()
	if err := cb.Query().Before("gorm:query").Register("tenant:query", tenantWhere); err != nil {
		return err
	}
	if err := cb.Row().Before("gorm:row").Register("tenant:row", tenantWhere); err != nil {
		return err
	}
	if err := cb.Update().Before("gorm:update").Register("tenant:update", tenantWhere); err != nil {
		return err
	}
	if err := cb.Delete().Before("gorm:delete").Register("tenant:delete", tenantWhere); err != nil {
		return err
	}
	return cb.Create().Before("gorm:create").Register("tenant:create", tenantFill)
}

func tenantFieldOf(tx *gorm.DB) *schema.Field {
	if tx.Statement.Schema == nil {
		return nil
	}
	return tx.Statement.Schema.LookUpField(tenantField)
}

func checkRawTableBypass(tx *gorm.DB) bool {
	if tx.Statement.Schema == nil && tx.Statement.Table != "" {
		if !ctxkit.IsSkipTenant(tx.Statement.Context) {
			_ = tx.AddError(ErrTenantMissing)
		}
		return true
	}
	return false
}

func tenantWhere(tx *gorm.DB) {
	if checkRawTableBypass(tx) {
		return
	}
	f := tenantFieldOf(tx)
	if f == nil {
		return
	}
	ctx := tx.Statement.Context
	if ctxkit.IsSkipTenant(ctx) {
		return
	}
	tid, ok := ctxkit.TenantID(ctx)
	if !ok {
		_ = tx.AddError(ErrTenantMissing)
		return
	}
	tx.Statement.AddClause(clause.Where{Exprs: []clause.Expression{
		clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: f.DBName}, Value: tid},
	}})
}

func tenantFill(tx *gorm.DB) {
	if checkRawTableBypass(tx) {
		return
	}
	f := tenantFieldOf(tx)
	if f == nil {
		return
	}
	ctx := tx.Statement.Context
	if ctxkit.IsSkipTenant(ctx) {
		return
	}
	tid, ok := ctxkit.TenantID(ctx)
	if !ok {
		_ = tx.AddError(ErrTenantMissing)
		return
	}
	rv := tx.Statement.ReflectValue
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			el := reflect.Indirect(rv.Index(i))
			if !el.IsValid() {
				continue
			}
			if el.Kind() == reflect.Map {
				if !setTenantInMap(el, f.DBName, tid) {
					_ = tx.AddError(ErrTenantMissing)
					return
				}
				continue
			}
			if err := f.Set(ctx, el, tid); err != nil {
				_ = tx.AddError(err)
				return
			}
		}
	case reflect.Struct:
		if err := f.Set(ctx, rv, tid); err != nil {
			_ = tx.AddError(err)
		}
	case reflect.Map:
		if !setTenantInMap(rv, f.DBName, tid) {
			_ = tx.AddError(ErrTenantMissing)
		}
	}
}

func setTenantInMap(m reflect.Value, col string, tid any) bool {
	if !m.IsValid() || m.Kind() != reflect.Map || m.IsNil() || m.Type().Key().Kind() != reflect.String {
		return false
	}
	val := reflect.ValueOf(tid)
	elemType := m.Type().Elem()
	if val.Type().AssignableTo(elemType) {
		m.SetMapIndex(reflect.ValueOf(col), val)
		return true
	}
	if elemType.Kind() != reflect.String && val.Type().ConvertibleTo(elemType) {
		m.SetMapIndex(reflect.ValueOf(col), val.Convert(elemType))
		return true
	}
	return false
}
