package role

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
)

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

// 保留编码：只能由系统初始化创建。
var reservedCodes = map[string]bool{model.RoleSuperAdmin: true, model.RoleTenantAdmin: true}

func toDTO(r *model.Role) RoleDTO {
	return RoleDTO{ID: r.ID, Code: r.Code, Name: r.Name, DataScope: r.DataScope, Sort: r.Sort,
		Status: r.Status, Builtin: r.Builtin, RequireMFA: r.RequireMFA, Remark: r.Remark, CreatedAt: r.CreatedAt}
}

func (s *Service) List(ctx context.Context, q *ListQuery) ([]RoleDTO, int64, error) {
	tx := db.From(ctx).Model(&model.Role{}).
		Scopes(query.Like(q.Keyword, "code", "name"), query.Eq("status", q.Status))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var roles []model.Role
	if err := tx.Order("sort, id").Scopes(query.Paginate(q.PageQuery)).Find(&roles).Error; err != nil {
		return nil, 0, err
	}
	out := make([]RoleDTO, len(roles))
	for i := range roles {
		out[i] = toDTO(&roles[i])
	}
	return out, total, nil
}

func (s *Service) Options(ctx context.Context) ([]OptionDTO, error) {
	var roles []model.Role
	if err := db.From(ctx).Where("status = ?", model.StatusEnabled).Order("sort, id").Find(&roles).Error; err != nil {
		return nil, err
	}
	out := make([]OptionDTO, len(roles))
	for i, r := range roles {
		out[i] = OptionDTO{ID: r.ID, Code: r.Code, Name: r.Name}
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id types.ID) (*RoleDTO, error) {
	r, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	d := toDTO(r)
	return &d, nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	if reservedCodes[req.Code] {
		return 0, errs.Validation(errs.FieldError{Field: "code", Message: "该编码为系统保留"})
	}
	if err := s.checkCodeUnique(ctx, req.Code, 0); err != nil {
		return 0, err
	}
	r := &model.Role{
		Code: req.Code, Name: req.Name, Sort: req.Sort, Status: req.Status, RequireMFA: req.RequireMFA, Remark: req.Remark,
		DataScope: model.DataScopeSelf, CreatedBy: ctxkit.UserID(ctx),
	}
	if err := db.From(ctx).Create(r).Error; err != nil {
		return 0, err
	}
	return r.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	r, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin {
		holds, err := s.userHoldsRole(ctx, ctxkit.UserID(ctx), r.ID)
		if err != nil {
			return err
		}
		if holds {
			if !snap.IsTenantAdmin() {
				return errs.ErrForbidden.WithMsg("不能修改自己所属角色")
			}
			if r.RequireMFA && (!req.RequireMFA || req.Status != model.StatusEnabled) {
				return errs.ErrForbidden.WithMsg("不能停用或取消自身持有的强制 MFA 角色")
			}
		}
	}
	if r.Builtin {
		if err := s.guardRoleAssign(ctx, r); err != nil {
			return err
		}
		if req.Code != r.Code {
			return errs.Biz("内置角色不能修改编码")
		}
		if req.Status != model.StatusEnabled {
			return errs.Biz("内置角色不能停用")
		}
	} else {
		if snap != nil && !snap.SuperAdmin && !snap.IsTenantAdmin() {
			if err := perm.CanAssignRole(ctx, r); err != nil {
				if errors.Is(err, errs.ErrForbidden) {
					return errs.ErrForbidden.WithMsg("无权操作超出自身权限或数据范围的角色")
				}
				return err
			}
			if err := s.guardRoleAssigneesInScope(ctx, snap, r.ID); err != nil {
				return err
			}
		}
		if reservedCodes[req.Code] {
			return errs.Validation(errs.FieldError{Field: "code", Message: "该编码为系统保留"})
		}
	}
	if err := s.checkCodeUnique(ctx, req.Code, id); err != nil {
		return err
	}
	if err := db.From(ctx).Model(&model.Role{}).Where("id = ?", id).Updates(map[string]any{
		"code": req.Code, "name": req.Name, "sort": req.Sort, "status": req.Status, "require_mfa": req.RequireMFA, "remark": req.Remark,
	}).Error; err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	r, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if r.Builtin {
		return errs.Biz("内置角色不能删除")
	}
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin && !snap.IsTenantAdmin() {
		holds, err := s.userHoldsRole(ctx, ctxkit.UserID(ctx), r.ID)
		if err != nil {
			return err
		}
		if holds {
			return errs.ErrForbidden.WithMsg("不能修改自己所属角色")
		}
		if err := perm.CanAssignRole(ctx, r); err != nil {
			if errors.Is(err, errs.ErrForbidden) {
				return errs.ErrForbidden.WithMsg("无权操作超出自身权限或数据范围的角色")
			}
			return err
		}
	}
	var n int64
	if err := db.From(ctx).Model(&model.UserRole{}).Where("role_id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Biz("角色已分配给 %d 个用户，不能删除", n)
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", id).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", id).Delete(&model.RoleDept{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Role{}, id).Error
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) GetPermissions(ctx context.Context, id types.ID) ([]types.ID, error) {
	if _, err := s.load(ctx, id); err != nil {
		return nil, err
	}
	ids := []types.ID{}
	err := db.From(ctx).Model(&model.RolePermission{}).Where("role_id = ?", id).Pluck("permission_id", &ids).Error
	return ids, err
}

// UpdatePermissions 分配权限；权限必须在当前租户可见范围（套餐）及操作者自身权限子集内。
func (s *Service) UpdatePermissions(ctx context.Context, id types.ID, permIDs []types.ID) error {
	r, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if reservedCodes[r.Code] {
		return errs.Biz("管理员角色自动拥有全部权限，无需分配")
	}
	if err := s.guardRoleAssign(ctx, r); err != nil {
		return err
	}
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin && !snap.IsTenantAdmin() {
		holds, err := s.userHoldsRole(ctx, ctxkit.UserID(ctx), r.ID)
		if err != nil {
			return err
		}
		if holds {
			return errs.ErrForbidden.WithMsg("不能修改自己所属角色")
		}
		if err := perm.CanAssignRole(ctx, r); err != nil {
			if errors.Is(err, errs.ErrForbidden) {
				return errs.ErrForbidden.WithMsg("无权操作超出自身权限或数据范围的角色")
			}
			return err
		}
		if err := s.guardRoleAssigneesInScope(ctx, snap, r.ID); err != nil {
			return err
		}
	}
	permIDs = types.Unique(permIDs)
	visible, err := s.app.Perm.VisiblePermissions(ctx, ctxkit.MustTenantID(ctx))
	if err != nil {
		return err
	}
	allowed := make(map[types.ID]struct{}, len(visible))
	for _, p := range visible {
		allowed[p.ID] = struct{}{}
	}
	for _, pid := range permIDs {
		if _, ok := allowed[pid]; !ok {
			return errs.Validation(errs.FieldError{Field: "permissionIds", Message: "包含不可分配的权限：" + pid.String()})
		}
	}
	if err := perm.CheckPermIDsSubset(snap, permIDs); err != nil {
		return err
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", id).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		if len(permIDs) == 0 {
			return nil
		}
		rows := make([]model.RolePermission, len(permIDs))
		for i, pid := range permIDs {
			rows[i] = model.RolePermission{RoleID: id, PermissionID: pid}
		}
		return tx.CreateInBatches(&rows, 500).Error
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) GetDataScope(ctx context.Context, id types.ID) (*DataScopeDTO, error) {
	r, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &DataScopeDTO{DataScope: r.DataScope, DeptIDs: []types.ID{}}
	if r.DataScope == model.DataScopeCustom {
		if err := db.From(ctx).Model(&model.RoleDept{}).Where("role_id = ?", id).Pluck("dept_id", &out.DeptIDs).Error; err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) UpdateDataScope(ctx context.Context, id types.ID, req *DataScopeDTO) error {
	r, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if reservedCodes[r.Code] {
		return errs.Biz("内置管理员角色的数据权限固定为全部")
	}
	if err := s.guardRoleAssign(ctx, r); err != nil {
		return err
	}
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin && !snap.IsTenantAdmin() {
		holds, err := s.userHoldsRole(ctx, ctxkit.UserID(ctx), r.ID)
		if err != nil {
			return err
		}
		if holds {
			return errs.ErrForbidden.WithMsg("不能修改自己所属角色")
		}
		if err := perm.CanAssignRole(ctx, r); err != nil {
			if errors.Is(err, errs.ErrForbidden) {
				return errs.ErrForbidden.WithMsg("无权操作超出自身权限或数据范围的角色")
			}
			return err
		}
		if err := s.guardRoleAssigneesInScope(ctx, snap, r.ID); err != nil {
			return err
		}
	}
	deptIDs := types.Unique(req.DeptIDs)
	if req.DataScope != model.DataScopeCustom {
		deptIDs = nil
	}
	if len(deptIDs) > 0 {
		var n int64
		if err := db.From(ctx).Model(&model.Dept{}).Where("id IN ?", deptIDs).Count(&n).Error; err != nil {
			return err
		}
		if int(n) != len(deptIDs) {
			return errs.Validation(errs.FieldError{Field: "deptIds", Message: "包含不存在的部门"})
		}
	}
	if err := perm.CheckDataScopeSubset(ctx, snap, req.DataScope, deptIDs); err != nil {
		return err
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.Role{}).Where("id = ?", id).Update("data_scope", req.DataScope).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", id).Delete(&model.RoleDept{}).Error; err != nil {
			return err
		}
		if len(deptIDs) == 0 {
			return nil
		}
		rows := make([]model.RoleDept, len(deptIDs))
		for i, did := range deptIDs {
			rows[i] = model.RoleDept{RoleID: id, DeptID: did}
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) userHoldsRole(ctx context.Context, uid, roleID types.ID) (bool, error) {
	if uid == 0 || roleID == 0 {
		return false, nil
	}
	var cnt int64
	err := db.From(ctx).Model(&model.UserRole{}).
		Where("user_id = ? AND role_id = ?", uid, roleID).
		Count(&cnt).Error
	return cnt > 0, err
}

func (s *Service) guardRoleAssigneesInScope(ctx context.Context, snap *perm.Snapshot, roleID types.ID) error {
	if snap == nil || snap.SuperAdmin || snap.IsTenantAdmin() || snap.DataAll {
		return nil
	}
	sub := db.From(ctx).Model(&model.UserRole{}).Select("user_id").Where("role_id = ?", roleID)
	tx := db.From(ctx).Model(&model.User{}).Where("id IN (?)", sub)
	if len(snap.DataDeptIDs) > 0 {
		tx = tx.Where("(dept_id = 0 OR dept_id NOT IN ?)", snap.DataDeptIDs)
	}
	var outside int64
	if err := tx.Count(&outside).Error; err != nil {
		return err
	}
	if outside > 0 {
		return errs.ErrForbidden.WithMsg("无权修改已分配给数据范围之外用户的角色")
	}
	return nil
}

func (s *Service) load(ctx context.Context, id types.ID) (*model.Role, error) {
	var r model.Role
	if err := db.From(ctx).First(&r, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("角色")
		}
		return nil, err
	}
	return &r, nil
}

func (s *Service) checkCodeUnique(ctx context.Context, code string, exceptID types.ID) error {
	var n int64
	tx := db.From(ctx).Model(&model.Role{}).Where("code = ?", code)
	if exceptID != 0 {
		tx = tx.Where("id <> ?", exceptID)
	}
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Conflict("角色编码 %s 已存在", code)
	}
	return nil
}
