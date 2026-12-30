package perm

import (
	"context"

	"gorm.io/gorm"
)

// DataScope 数据权限 Scope：按当前用户的数据权限过滤列表。
//
//	deptColumn  记录所属部门列，如 "sys_user.dept_id"
//	ownerColumn 记录所属人列，如 "sys_user.created_by"；为空时 self 范围退化为不可见
//
// 使用：db.From(ctx).Model(&X{}).Scopes(perm.DataScope(ctx, "x.dept_id", "x.created_by"))
func DataScope(ctx context.Context, deptColumn, ownerColumn string) func(*gorm.DB) *gorm.DB {
	return func(tx *gorm.DB) *gorm.DB {
		snap := SnapshotFrom(ctx)
		if snap == nil {
			// 未经过权限中间件（例如内部调用）时不做数据过滤
			return tx
		}
		if snap.DataAll {
			return tx
		}
		hasDept := len(snap.DataDeptIDs) > 0 && deptColumn != ""
		hasSelf := snap.DataSelf && ownerColumn != ""
		switch {
		case hasDept && hasSelf:
			return tx.Where("("+deptColumn+" IN ? OR "+ownerColumn+" = ?)", snap.DataDeptIDs, snap.UserID)
		case hasDept:
			return tx.Where(deptColumn+" IN ?", snap.DataDeptIDs)
		case hasSelf:
			return tx.Where(ownerColumn+" = ?", snap.UserID)
		default:
			return tx.Where("1 = 0")
		}
	}
}
