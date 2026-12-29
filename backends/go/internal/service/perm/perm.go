package perm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/tenantsvc"
)

const snapshotTTL = 30 * time.Minute

// Snapshot 用户在当前租户下的有效权限快照（缓存）。
type Snapshot struct {
	UserID     types.ID   `json:"userId"`
	DeptID     types.ID   `json:"deptId"`
	SuperAdmin bool       `json:"superAdmin"`
	RoleCodes  []string   `json:"roleCodes"`
	PermIDs    []types.ID `json:"permIds"`
	Codes      []string   `json:"codes"`
	// 数据权限：DataAll 为真时不过滤；否则可见 = dept_id IN DataDeptIDs 或（DataSelf 且属于本人）
	DataAll     bool       `json:"dataAll"`
	DataDeptIDs []types.ID `json:"dataDeptIds"`
	DataSelf    bool       `json:"dataSelf"`

	codeSet map[string]struct{}
}

// Has 是否拥有权限码。超级管理员拥有全部权限。
func (s *Snapshot) Has(code string) bool {
	if code == "" || s.SuperAdmin {
		return true
	}
	if s.codeSet == nil {
		s.codeSet = make(map[string]struct{}, len(s.Codes))
		for _, c := range s.Codes {
			s.codeSet[c] = struct{}{}
		}
	}
	_, ok := s.codeSet[code]
	return ok
}

type ctxKey struct{}

// WithSnapshot 将快照放入 context（权限中间件调用）。
func WithSnapshot(ctx context.Context, s *Snapshot) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

// SnapshotFrom 读取 context 中的快照。
func SnapshotFrom(ctx context.Context) *Snapshot {
	s, _ := ctx.Value(ctxKey{}).(*Snapshot)
	return s
}

// Service 权限计算与缓存。
type Service struct {
	cache   cache.Cache
	tenants *tenantsvc.Service
}

func New(c cache.Cache, t *tenantsvc.Service) *Service {
	return &Service{cache: c, tenants: t}
}

func verKey(tid types.ID) string { return "permver:" + tid.String() }

func (s *Service) version(ctx context.Context, tid types.ID) string {
	v, ok, _ := s.cache.Get(ctx, verKey(tid))
	if !ok {
		return "0"
	}
	return v
}

// BumpTenant 使某租户下所有用户的权限快照失效。
// 在角色权限、用户角色、数据权限、部门结构变更后调用。
func (s *Service) BumpTenant(ctx context.Context, tid types.ID) {
	_, _ = s.cache.Incr(ctx, verKey(tid), 0)
}

// BumpCurrent 使当前租户的权限快照失效。
func (s *Service) BumpCurrent(ctx context.Context) {
	s.BumpTenant(ctx, ctxkit.MustTenantID(ctx))
}

// BumpPackage 使使用某套餐的所有租户权限快照失效。
func (s *Service) BumpPackage(ctx context.Context, packageID types.ID) error {
	var ids []types.ID
	if err := db.From(ctx).Model(&model.Tenant{}).Where("package_id = ?", packageID).Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		s.BumpTenant(ctx, id)
	}
	return nil
}

// BumpAll 使所有租户权限快照失效（菜单定义变更时调用）。
func (s *Service) BumpAll(ctx context.Context) error {
	var ids []types.ID
	if err := db.From(ctx).Model(&model.Tenant{}).Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		s.BumpTenant(ctx, id)
	}
	return nil
}

// Get 获取用户权限快照（ctx 中必须已设置租户）。
func (s *Service) Get(ctx context.Context, uid types.ID) (*Snapshot, error) {
	tid := ctxkit.MustTenantID(ctx)
	key := fmt.Sprintf("perm:%s:%s:%s", tid, s.version(ctx, tid), uid)
	if v, ok, _ := s.cache.Get(ctx, key); ok {
		var snap Snapshot
		if json.Unmarshal([]byte(v), &snap) == nil {
			return &snap, nil
		}
	}
	snap, err := s.compute(ctx, tid, uid)
	if err != nil {
		return nil, err
	}
	if b, err := json.Marshal(snap); err == nil {
		_ = s.cache.Set(ctx, key, string(b), snapshotTTL)
	}
	return snap, nil
}

// VisiblePermissions 当前租户可见（可被分配）的全部权限：
// 启用 + 功能开关开启 + 非平台租户排除 platformOnly + 非平台租户受套餐限制。
func (s *Service) VisiblePermissions(ctx context.Context, tid types.ID) ([]model.Permission, error) {
	var all []model.Permission
	if err := db.From(ctx).Where("status = ?", model.StatusEnabled).Order("sort, id").Find(&all).Error; err != nil {
		return nil, err
	}
	platform := s.tenants.IsPlatform(tid)
	var allowed map[types.ID]struct{}
	if s.tenants.Enabled() && !platform {
		ids, err := s.packagePermIDs(ctx, tid)
		if err != nil {
			return nil, err
		}
		allowed = make(map[types.ID]struct{}, len(ids))
		for _, id := range ids {
			allowed[id] = struct{}{}
		}
	}
	out := make([]model.Permission, 0, len(all))
	for _, p := range all {
		if !s.tenants.FeatureEnabled(p.Feature) {
			continue
		}
		if p.PlatformOnly && !platform {
			continue
		}
		if allowed != nil {
			if _, ok := allowed[p.ID]; !ok {
				continue
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// packagePermIDs 租户套餐中的权限 ID；套餐停用或不存在时为空。
func (s *Service) packagePermIDs(ctx context.Context, tid types.ID) ([]types.ID, error) {
	t, err := s.tenants.Get(ctx, tid)
	if err != nil {
		return nil, err
	}
	var pkg model.TenantPackage
	if err := db.From(ctx).First(&pkg, t.PackageID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if pkg.Status != model.StatusEnabled {
		return nil, nil
	}
	var ids []types.ID
	err = db.From(ctx).Model(&model.TenantPackagePermission{}).Where("package_id = ?", pkg.ID).Pluck("permission_id", &ids).Error
	return ids, err
}

func (s *Service) compute(ctx context.Context, tid, uid types.ID) (*Snapshot, error) {
	var user model.User
	if err := db.From(ctx).Select("id", "dept_id", "status").First(&user, uid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrSessionInvalid
		}
		return nil, err
	}
	if user.Status != model.StatusEnabled {
		return nil, errs.ErrUserDisabled
	}

	var roles []model.Role
	err := db.From(ctx).
		Where("id IN (?)", db.From(ctx).Model(&model.UserRole{}).Select("role_id").Where("user_id = ?", uid)).
		Where("status = ?", model.StatusEnabled).
		Find(&roles).Error
	if err != nil {
		return nil, err
	}

	visible, err := s.VisiblePermissions(ctx, tid)
	if err != nil {
		return nil, err
	}

	snap := &Snapshot{UserID: uid, DeptID: user.DeptID}
	platform := s.tenants.IsPlatform(tid)
	allPerms := false
	roleIDs := make([]types.ID, 0, len(roles))
	for _, r := range roles {
		snap.RoleCodes = append(snap.RoleCodes, r.Code)
		roleIDs = append(roleIDs, r.ID)
		if r.Code == model.RoleSuperAdmin && platform {
			snap.SuperAdmin = true
		}
		if r.Code == model.RoleSuperAdmin || r.Code == model.RoleTenantAdmin {
			allPerms = true // 管理员拥有当前租户可见的全部权限
		}
	}

	// 功能权限
	if allPerms {
		for _, p := range visible {
			snap.PermIDs = append(snap.PermIDs, p.ID)
		}
	} else if len(roleIDs) > 0 {
		var granted []types.ID
		if err := db.From(ctx).Model(&model.RolePermission{}).Where("role_id IN ?", roleIDs).
			Distinct().Pluck("permission_id", &granted).Error; err != nil {
			return nil, err
		}
		set := make(map[types.ID]struct{}, len(granted))
		for _, id := range granted {
			set[id] = struct{}{}
		}
		for _, p := range visible {
			if _, ok := set[p.ID]; ok {
				snap.PermIDs = append(snap.PermIDs, p.ID)
			}
		}
	}
	codeSet := map[string]struct{}{}
	permByID := make(map[types.ID]model.Permission, len(visible))
	for _, p := range visible {
		permByID[p.ID] = p
	}
	for _, id := range snap.PermIDs {
		if c := permByID[id].Code; c != "" {
			codeSet[c] = struct{}{}
		}
	}
	for c := range codeSet {
		snap.Codes = append(snap.Codes, c)
	}
	sort.Strings(snap.Codes)

	// 数据权限（多角色取并集）
	if err := s.computeDataScope(ctx, snap, roles); err != nil {
		return nil, err
	}
	return snap, nil
}

func (s *Service) computeDataScope(ctx context.Context, snap *Snapshot, roles []model.Role) error {
	if snap.SuperAdmin {
		snap.DataAll = true
		return nil
	}
	depts := map[types.ID]struct{}{}
	var customRoles []types.ID
	for _, r := range roles {
		switch r.DataScope {
		case model.DataScopeAll:
			snap.DataAll = true
			return nil
		case model.DataScopeDept:
			if snap.DeptID != 0 {
				depts[snap.DeptID] = struct{}{}
			}
		case model.DataScopeDeptAndChild:
			if snap.DeptID != 0 {
				ids, err := DeptAndChildren(ctx, snap.DeptID)
				if err != nil {
					return err
				}
				for _, id := range ids {
					depts[id] = struct{}{}
				}
			}
		case model.DataScopeSelf:
			snap.DataSelf = true
		case model.DataScopeCustom:
			customRoles = append(customRoles, r.ID)
		}
	}
	if len(customRoles) > 0 {
		var ids []types.ID
		if err := db.From(ctx).Model(&model.RoleDept{}).Where("role_id IN ?", customRoles).Distinct().Pluck("dept_id", &ids).Error; err != nil {
			return err
		}
		for _, id := range ids {
			depts[id] = struct{}{}
		}
	}
	for id := range depts {
		snap.DataDeptIDs = append(snap.DataDeptIDs, id)
	}
	return nil
}

// DeptAndChildren 返回部门自身及全部下级部门 ID（基于 ancestors 物化路径）。
func DeptAndChildren(ctx context.Context, deptID types.ID) ([]types.ID, error) {
	var d model.Dept
	if err := db.From(ctx).Select("id", "ancestors").First(&d, deptID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	path := d.Ancestors + "," + d.ID.String()
	var ids []types.ID
	err := db.From(ctx).Model(&model.Dept{}).
		Where("id = ? OR ancestors = ? OR ancestors LIKE ?", d.ID, path, strings.ReplaceAll(path, "_", `\_`)+",%").
		Pluck("id", &ids).Error
	return ids, err
}
