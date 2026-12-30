package tenant

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/strx"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/session"
)

// 不能作为租户编码（子域名）的保留字。
var reservedTenantCodes = map[string]bool{"platform": true, "www": true, "api": true, "admin": true, "app": true, "static": true}

// Service 租户与套餐管理（平台功能，依赖 tenant 功能开关）。
type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) requirePlatform(ctx context.Context) error {
	if !s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx)) {
		return errs.ErrForbidden
	}
	return nil
}

// ---------------- 租户 ----------------

func (s *Service) List(ctx context.Context, q *ListQuery) ([]TenantDTO, int64, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return nil, 0, err
	}
	tx := db.From(ctx).Model(&model.Tenant{}).
		Scopes(query.Like(q.Keyword, "code", "name", "contact_name"), query.Eq("status", q.Status))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Tenant
	if err := tx.Order("id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out, err := s.toDTOs(ctx, rows)
	return out, total, err
}

func (s *Service) Get(ctx context.Context, id types.ID) (*TenantDTO, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return nil, err
	}
	t, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	out, err := s.toDTOs(ctx, []model.Tenant{*t})
	if err != nil {
		return nil, err
	}
	return &out[0], nil
}

// Create 新建租户，并在该租户下初始化根部门、租户管理员角色与管理员账号。
func (s *Service) Create(ctx context.Context, req *CreateRequest) (types.ID, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return 0, err
	}
	if reservedTenantCodes[req.Code] {
		return 0, errs.Validation(errs.FieldError{Field: "code", Message: "该编码为系统保留"})
	}
	var n int64
	if err := db.From(ctx).Model(&model.Tenant{}).Where("code = ?", req.Code).Count(&n).Error; err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, errs.Conflict("租户编码 %s 已存在", req.Code)
	}
	if err := s.checkPackage(ctx, req.PackageID); err != nil {
		return 0, err
	}
	if msg := security.ValidatePassword(req.AdminPassword, s.app.Configs.PasswordPolicy(ctx)); msg != "" {
		return 0, errs.Validation(errs.FieldError{Field: "adminPassword", Message: msg})
	}
	hash, err := security.HashPassword(req.AdminPassword)
	if err != nil {
		return 0, err
	}

	now := time.Now().UTC()
	t := &model.Tenant{
		Code: req.Code, Name: req.Name, PackageID: req.PackageID, ContactName: req.ContactName,
		ContactPhone: req.ContactPhone, Status: req.Status, MaxUsers: req.MaxUsers, ExpireAt: req.ExpireAt, Remark: req.Remark,
	}
	t.ID = idgen.Next()
	tctx := ctxkit.WithTenant(ctx, t.ID) // 后续数据写入新租户
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(t).Error; err != nil {
			return err
		}
		ttx := tx.WithContext(tctx)
		dept := &model.Dept{ParentID: 0, Ancestors: "0", Name: req.Name, Status: model.StatusEnabled}
		if err := ttx.Create(dept).Error; err != nil {
			return err
		}
		role := &model.Role{Code: model.RoleTenantAdmin, Name: "租户管理员", DataScope: model.DataScopeAll,
			Status: model.StatusEnabled, Builtin: true, Remark: "自动拥有套餐内全部权限"}
		if err := ttx.Create(role).Error; err != nil {
			return err
		}
		admin := &model.User{DeptID: dept.ID, Username: req.AdminUsername, PasswordHash: hash,
			Nickname: "管理员", Status: model.StatusEnabled, PwdChangedAt: &now, CreatedBy: ctxkit.UserID(ctx)}
		if err := ttx.Create(admin).Error; err != nil {
			return err
		}
		if err := ttx.Create(&model.UserPasswordHistory{
			ID: idgen.Next(), UserID: admin.ID, PasswordHash: hash, CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		return ttx.Create(&model.UserRole{UserID: admin.ID, RoleID: role.ID}).Error
	})
	if err != nil {
		return 0, err
	}
	s.app.Tenants.Invalidate(ctx, t.ID)
	return t.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *UpdateRequest) error {
	if err := s.requirePlatform(ctx); err != nil {
		return err
	}
	t, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	platform := s.app.Tenants.IsPlatform(id)
	if platform {
		if req.Status != model.StatusEnabled || req.ExpireAt != nil {
			return errs.Biz("平台租户不能停用或设置过期时间")
		}
		req.PackageID = 0
		req.MaxUsers = 0
	} else if err := s.checkPackage(ctx, req.PackageID); err != nil {
		return err
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.Tenant{}).Where("id = ?", id).Updates(map[string]any{
			"name": req.Name, "package_id": req.PackageID, "contact_name": req.ContactName,
			"contact_phone": req.ContactPhone, "status": req.Status, "max_users": req.MaxUsers, "expire_at": req.ExpireAt, "remark": req.Remark,
		}).Error; err != nil {
			return err
		}
		// 切换套餐时，同步收回该租户角色中超出新套餐范围的残留权限
		if !platform && t.PackageID != req.PackageID {
			var allowedIDs []types.ID
			if err := tx.Model(&model.TenantPackagePermission{}).
				Where("package_id = ?", req.PackageID).
				Pluck("permission_id", &allowedIDs).Error; err != nil {
				return err
			}
			ttx := tx.WithContext(ctxkit.WithTenant(ctx, id))
			del := ttx.Model(&model.RolePermission{})
			if len(allowedIDs) > 0 {
				del = del.Where("permission_id NOT IN ?", allowedIDs)
			} else {
				del = del.Where("1 = 1")
			}
			if err := del.Delete(&model.RolePermission{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.app.Tenants.Invalidate(ctx, id)
	if t.PackageID != req.PackageID {
		s.app.Perm.BumpTenant(ctx, id)
	}
	now := time.Now().UTC()
	if !platform && (req.Status != model.StatusEnabled || (req.ExpireAt != nil && !now.Before(*req.ExpireAt))) {
		_ = s.app.Session.RevokeTenant(ctx, id, s.app.SSE)
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	if err := s.requirePlatform(ctx); err != nil {
		return err
	}
	if s.app.Tenants.IsPlatform(id) {
		return errs.Biz("平台租户不能删除")
	}
	if _, err := s.load(ctx, id); err != nil {
		return err
	}
	if err := db.From(ctx).Delete(&model.Tenant{}, id).Error; err != nil {
		return err
	}
	// 该租户的所有会话立即失效
	_ = s.app.Session.RevokeTenant(ctx, id, s.app.SSE)
	s.app.Tenants.Invalidate(ctx, id)
	return nil
}

// Impersonate 平台管理员以审计会话切换至目标租户管理员视角。
func (s *Service) Impersonate(ctx context.Context, targetTenantID types.ID, ip, ua string) (*session.TokenPair, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return nil, err
	}
	if s.app.Tenants.IsPlatform(targetTenantID) {
		return nil, errs.Biz("当前已在平台租户视角")
	}
	t, err := s.load(ctx, targetTenantID)
	if err != nil {
		return nil, err
	}
	if !t.Active(time.Now()) {
		return nil, errs.ErrTenantDisabled
	}

	tctx := ctxkit.WithTenant(ctx, t.ID)
	var adminUser model.User
	err = db.From(tctx).
		Where("status = ? AND id IN (?)", model.StatusEnabled,
			db.From(tctx).Model(&model.UserRole{}).Select("user_id").
				Where("role_id IN (?)", db.From(tctx).Model(&model.Role{}).Select("id").Where("code = ?", model.RoleTenantAdmin)),
		).Order("id").First(&adminUser).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = db.From(tctx).Where("status = ?", model.StatusEnabled).Order("id").First(&adminUser).Error
	}
	if err != nil {
		return nil, errs.Biz("目标租户下暂无可用账号")
	}

	operator := ctxkit.IdentityFrom(ctx).Username
	auditUA := strx.TruncateUTF8("[impersonated-by:"+operator+"] "+ua, 500)
	tokens, err := s.app.Session.CreateImpersonated(tctx, &adminUser, ip, auditUA)
	if err != nil {
		return nil, err
	}
	tokens.MustChangePwd = false
	tokens.MFASetupRequired = false
	_ = db.From(tctx).Create(&model.LoginLog{
		ID:        idgen.Next(),
		UserID:    adminUser.ID,
		Username:  adminUser.Username,
		IP:        ip,
		UserAgent: auditUA,
		Status:    model.StatusEnabled,
		Message:   "平台管理员切换视角 (" + operator + ")",
		CreatedAt: time.Now().UTC(),
	}).Error
	return tokens, nil
}

func (s *Service) load(ctx context.Context, id types.ID) (*model.Tenant, error) {
	var t model.Tenant
	if err := db.From(ctx).First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("租户")
		}
		return nil, err
	}
	return &t, nil
}

func (s *Service) checkPackage(ctx context.Context, id types.ID) error {
	var p model.TenantPackage
	if err := db.From(ctx).First(&p, id).Error; err != nil || p.Status != model.StatusEnabled {
		return errs.Validation(errs.FieldError{Field: "packageId", Message: "套餐不存在或已停用"})
	}
	return nil
}

func (s *Service) toDTOs(ctx context.Context, rows []model.Tenant) ([]TenantDTO, error) {
	pkgIDs := make([]types.ID, 0, len(rows))
	tIDs := make([]types.ID, 0, len(rows))
	for _, r := range rows {
		pkgIDs = append(pkgIDs, r.PackageID)
		tIDs = append(tIDs, r.ID)
	}
	names := map[types.ID]string{}
	if ids := types.Unique(pkgIDs); len(ids) > 0 {
		var pkgs []model.TenantPackage
		if err := db.From(ctx).Select("id", "name").Where("id IN ?", ids).Find(&pkgs).Error; err != nil {
			return nil, err
		}
		for _, p := range pkgs {
			names[p.ID] = p.Name
		}
	}
	userCounts := map[types.ID]int64{}
	if len(tIDs) > 0 {
		type cntRow struct {
			TenantID types.ID
			Cnt      int64
		}
		var cnts []cntRow
		// 平台列表统计各租户账号数，显式跳过当前会话租户过滤
		if err := db.From(ctxkit.SkipTenant(ctx)).Model(&model.User{}).
			Select("tenant_id, COUNT(*) AS cnt").
			Where("tenant_id IN ?", tIDs).
			Group("tenant_id").
			Scan(&cnts).Error; err != nil {
			return nil, err
		}
		for _, c := range cnts {
			userCounts[c.TenantID] = c.Cnt
		}
	}
	out := make([]TenantDTO, len(rows))
	for i, r := range rows {
		isPlatform := s.app.Tenants.IsPlatform(r.ID)
		eff, err := s.app.Tenants.EffectiveMaxUsers(ctx, nil, r.ID)
		if err != nil {
			return nil, err
		}
		out[i] = TenantDTO{
			ID: r.ID, Code: r.Code, Name: r.Name, PackageID: r.PackageID, PackageName: names[r.PackageID],
			ContactName: r.ContactName, ContactPhone: r.ContactPhone, Status: r.Status,
			MaxUsers: r.MaxUsers, EffectiveMaxUsers: eff, UserCount: userCounts[r.ID],
			ExpireAt: r.ExpireAt, Remark: r.Remark, IsPlatform: isPlatform, CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

// ---------------- 套餐 ----------------

func (s *Service) ListPackages(ctx context.Context, q *PackageListQuery) ([]PackageDTO, int64, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return nil, 0, err
	}
	tx := db.From(ctx).Model(&model.TenantPackage{}).Scopes(query.Like(q.Keyword, "name"))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.TenantPackage
	if err := tx.Order("id").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]types.ID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	perms := map[types.ID][]types.ID{}
	if len(ids) > 0 {
		var links []model.TenantPackagePermission
		if err := db.From(ctx).Where("package_id IN ?", ids).Find(&links).Error; err != nil {
			return nil, 0, err
		}
		for _, l := range links {
			perms[l.PackageID] = append(perms[l.PackageID], l.PermissionID)
		}
	}
	out := make([]PackageDTO, len(rows))
	for i, r := range rows {
		p := perms[r.ID]
		if p == nil {
			p = []types.ID{}
		}
		out[i] = PackageDTO{ID: r.ID, Name: r.Name, Status: r.Status, MaxUsers: r.MaxUsers, Remark: r.Remark, PermissionIDs: p, CreatedAt: r.CreatedAt}
	}
	return out, total, nil
}

func (s *Service) GetPackage(ctx context.Context, id types.ID) (*PackageDTO, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return nil, err
	}
	var p model.TenantPackage
	if err := db.From(ctx).First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("套餐")
		}
		return nil, err
	}
	ids := []types.ID{}
	if err := db.From(ctx).Model(&model.TenantPackagePermission{}).Where("package_id = ?", id).Pluck("permission_id", &ids).Error; err != nil {
		return nil, err
	}
	return &PackageDTO{ID: p.ID, Name: p.Name, Status: p.Status, MaxUsers: p.MaxUsers, Remark: p.Remark, PermissionIDs: ids, CreatedAt: p.CreatedAt}, nil
}

func (s *Service) PackageOptions(ctx context.Context) ([]OptionDTO, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return nil, err
	}
	var rows []model.TenantPackage
	if err := db.From(ctx).Where("status = ?", model.StatusEnabled).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OptionDTO, len(rows))
	for i, r := range rows {
		out[i] = OptionDTO{ID: r.ID, Label: r.Name}
	}
	return out, nil
}

func (s *Service) CreatePackage(ctx context.Context, req *PackageSaveRequest) (types.ID, error) {
	if err := s.requirePlatform(ctx); err != nil {
		return 0, err
	}
	if err := s.checkPackageName(ctx, req.Name, 0); err != nil {
		return 0, err
	}
	permIDs, err := s.checkPackagePerms(ctx, req.PermissionIDs)
	if err != nil {
		return 0, err
	}
	p := &model.TenantPackage{Name: req.Name, Status: req.Status, MaxUsers: req.MaxUsers, Remark: req.Remark}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		return replacePackagePerms(tx, p.ID, permIDs)
	})
	return p.ID, err
}

// UpdatePackage 修改套餐；被移除的权限同步从使用该套餐的租户角色中收回。
func (s *Service) UpdatePackage(ctx context.Context, id types.ID, req *PackageSaveRequest) error {
	if err := s.requirePlatform(ctx); err != nil {
		return err
	}
	if _, err := s.GetPackage(ctx, id); err != nil {
		return err
	}
	if err := s.checkPackageName(ctx, req.Name, id); err != nil {
		return err
	}
	permIDs, err := s.checkPackagePerms(ctx, req.PermissionIDs)
	if err != nil {
		return err
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.TenantPackage{}).Where("id = ?", id).Updates(map[string]any{
			"name": req.Name, "status": req.Status, "max_users": req.MaxUsers, "remark": req.Remark,
		}).Error; err != nil {
			return err
		}
		if err := replacePackagePerms(tx, id, permIDs); err != nil {
			return err
		}
		// 跨租户收回角色权限（平台操作）
		tenantIDs := tx.Model(&model.Tenant{}).Select("id").Where("package_id = ?", id)
		del := tx.WithContext(ctxkit.SkipTenant(ctx)).Where("tenant_id IN (?)", tenantIDs)
		if len(permIDs) > 0 {
			del = del.Where("permission_id NOT IN ?", permIDs)
		}
		return del.Delete(&model.RolePermission{}).Error
	})
	if err != nil {
		return err
	}
	return s.app.Perm.BumpPackage(ctx, id)
}

func (s *Service) DeletePackage(ctx context.Context, id types.ID) error {
	if err := s.requirePlatform(ctx); err != nil {
		return err
	}
	var n int64
	if err := db.From(ctx).Model(&model.Tenant{}).Where("package_id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Biz("套餐正在被 %d 个租户使用，不能删除", n)
	}
	return db.Tx(ctx, func(tx *gorm.DB) error {
		res := tx.Delete(&model.TenantPackage{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound("套餐")
		}
		return tx.Where("package_id = ?", id).Delete(&model.TenantPackagePermission{}).Error
	})
}

func (s *Service) checkPackageName(ctx context.Context, name string, exceptID types.ID) error {
	var n int64
	tx := db.From(ctx).Model(&model.TenantPackage{}).Where("name = ?", name)
	if exceptID != 0 {
		tx = tx.Where("id <> ?", exceptID)
	}
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Conflict("套餐名称 %s 已存在", name)
	}
	return nil
}

// checkPackagePerms 套餐只能包含已存在且非平台专属的权限。
func (s *Service) checkPackagePerms(ctx context.Context, ids []types.ID) ([]types.ID, error) {
	ids = types.Unique(ids)
	if len(ids) == 0 {
		return ids, nil
	}
	var n int64
	if err := db.From(ctx).Model(&model.Permission{}).Where("id IN ? AND platform_only = ?", ids, false).Count(&n).Error; err != nil {
		return nil, err
	}
	if int(n) != len(ids) {
		return nil, errs.Validation(errs.FieldError{Field: "permissionIds", Message: "包含不存在或平台专属的权限"})
	}
	return ids, nil
}

func replacePackagePerms(tx *gorm.DB, pkgID types.ID, permIDs []types.ID) error {
	if err := tx.Where("package_id = ?", pkgID).Delete(&model.TenantPackagePermission{}).Error; err != nil {
		return err
	}
	if len(permIDs) == 0 {
		return nil
	}
	rows := make([]model.TenantPackagePermission, len(permIDs))
	for i, pid := range permIDs {
		rows[i] = model.TenantPackagePermission{PackageID: pkgID, PermissionID: pid}
	}
	return tx.CreateInBatches(&rows, 500).Error
}
