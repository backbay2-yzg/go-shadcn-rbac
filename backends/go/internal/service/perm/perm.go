package perm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	"rbac/server/internal/service/featuresvc"
	"rbac/server/internal/service/tenantsvc"
)

const snapshotTTL = 30 * time.Minute

// Snapshot 用户在当前租户下的有效权限快照（缓存）。
type Snapshot struct {
	UserID        types.ID   `json:"userId"`
	DeptID        types.ID   `json:"deptId"`
	SuperAdmin    bool       `json:"superAdmin"`
	TenantAdmin   bool       `json:"tenantAdmin"`
	MustChangePwd bool       `json:"mustChangePwd"`
	PwdChangedAt  *time.Time `json:"pwdChangedAt,omitempty"`
	RequireMFA    bool       `json:"requireMfa"`
	MFAEnabled    bool       `json:"mfaEnabled"`
	RoleCodes     []string   `json:"roleCodes"`
	PermIDs       []types.ID `json:"permIds"`
	Codes         []string   `json:"codes"`
	// 数据权限：DataAll 为真时不过滤；否则可见 = dept_id IN DataDeptIDs 或（DataSelf 且属于本人）
	DataAll              bool       `json:"dataAll"`
	DataDeptIDs          []types.ID `json:"dataDeptIds"`
	DataSelf             bool       `json:"dataSelf"`
	HasDeptScope         bool       `json:"hasDeptScope,omitempty"`
	HasDeptAndChildScope bool       `json:"hasDeptAndChildScope,omitempty"`

	codeSet map[string]struct{}
}

func (s *Snapshot) initCodeSet() {
	if s == nil {
		return
	}
	s.codeSet = make(map[string]struct{}, len(s.Codes))
	for _, c := range s.Codes {
		s.codeSet[c] = struct{}{}
	}
}

// Has 是否拥有权限码。超级管理员拥有全部权限。
func (s *Snapshot) Has(code string) bool {
	if code == "" || s.SuperAdmin {
		return true
	}
	if s.codeSet == nil {
		s.initCodeSet()
	}
	_, ok := s.codeSet[code]
	return ok
}

// IsTenantAdmin 是否持有租户管理员角色。
func (s *Snapshot) IsTenantAdmin() bool {
	return s != nil && (s.TenantAdmin || slices.Contains(s.RoleCodes, model.RoleTenantAdmin))
}

// HasRole 是否持有指定角色编码。
func (s *Snapshot) HasRole(code string) bool {
	return s != nil && slices.Contains(s.RoleCodes, code)
}

// MFASetupRequired 是否因角色强制要求 MFA 且尚未绑定而需阻断常规操作。
func (s *Snapshot) MFASetupRequired(mfaFeatureEnabled bool) bool {
	return mfaFeatureEnabled && s != nil && s.RequireMFA && !s.MFAEnabled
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
	cache    cache.Cache
	tenants  *tenantsvc.Service
	features *featuresvc.Service
}

func New(c cache.Cache, t *tenantsvc.Service, f *featuresvc.Service) *Service {
	return &Service{cache: c, tenants: t, features: f}
}

func globalVerKey() string        { return "permver:global" }
func verKey(tid types.ID) string  { return "permver:" + tid.String() }

func (s *Service) version(ctx context.Context, tid types.ID) string {
	gv, ok, _ := s.cache.Get(ctx, globalVerKey())
	if !ok {
		gv = "0"
	}
	tv, ok, _ := s.cache.Get(ctx, verKey(tid))
	if !ok {
		tv = "0"
	}
	return gv + ":" + tv
}

// BumpTenant 使某租户下所有用户的权限快照失效。
// 在角色权限、用户角色、数据权限、部门结构、MFA 状态变更后调用。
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

// BumpAll 使所有租户权限快照失效（菜单定义变更时调用，O(1) 全局版本自增）。
func (s *Service) BumpAll(ctx context.Context) error {
	_, err := s.cache.Incr(ctx, globalVerKey(), 0)
	return err
}

// Get 获取用户权限快照（ctx 中必须已设置租户）。
func (s *Service) Get(ctx context.Context, uid types.ID) (*Snapshot, error) {
	tid := ctxkit.MustTenantID(ctx)
	key := fmt.Sprintf("perm:%s:%s:%s", tid, s.version(ctx, tid), uid)
	if v, ok, _ := s.cache.Get(ctx, key); ok {
		var snap Snapshot
		if json.Unmarshal([]byte(v), &snap) == nil {
			snap.initCodeSet()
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
// 1. 启用 + 功能开关开启 + 非平台租户排除 platformOnly，并对祖先链执行闭合裁剪（停用父目录/菜单级联失效其后代）；
// 2. 非平台租户受套餐限制，且自动保留套餐已授权限的有效祖先目录（防止仅勾选叶子权限的套餐被误裁）。
func (s *Service) VisiblePermissions(ctx context.Context, tid types.ID) ([]model.Permission, error) {
	var all []model.Permission
	if err := db.From(ctx).Where("status = ?", model.StatusEnabled).Order("sort, id").Find(&all).Error; err != nil {
		return nil, err
	}
	platform := s.tenants.IsPlatform(tid)

	candidates := make([]model.Permission, 0, len(all))
	candByID := make(map[types.ID]model.Permission, len(all))
	for _, p := range all {
		if !s.features.Enabled(p.Feature) {
			continue
		}
		if p.PlatformOnly && !platform {
			continue
		}
		candidates = append(candidates, p)
		candByID[p.ID] = p
	}

	// 祖先链闭合校验：任意祖先停用/开关关闭/越权时，后代权限一律不可见
	eligible := make([]model.Permission, 0, len(candidates))
	eligibleByID := make(map[types.ID]model.Permission, len(candidates))
	for _, p := range candidates {
		if hasActiveAncestorChain(p, candByID) {
			eligible = append(eligible, p)
			eligibleByID[p.ID] = p
		}
	}

	if !s.tenants.Enabled() || platform {
		return eligible, nil
	}

	ids, err := s.packagePermIDs(ctx, tid)
	if err != nil {
		return nil, err
	}
	allowed := make(map[types.ID]struct{}, len(ids))
	for _, id := range ids {
		p, ok := eligibleByID[id]
		if !ok {
			continue
		}
		allowed[id] = struct{}{}
		// 自动保留叶子权限的有效祖先目录，保证菜单树结构完整且不扩大任何按钮/菜单 API 权限
		seen := map[types.ID]struct{}{id: {}}
		for cur := p.ParentID; cur != 0; {
			if _, dup := seen[cur]; dup {
				break
			}
			seen[cur] = struct{}{}
			anc, ok := eligibleByID[cur]
			if !ok || anc.Type != model.PermDir {
				break
			}
			allowed[anc.ID] = struct{}{}
			cur = anc.ParentID
		}
	}

	out := make([]model.Permission, 0, len(allowed))
	for _, p := range eligible {
		if _, ok := allowed[p.ID]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func hasActiveAncestorChain(p model.Permission, byID map[types.ID]model.Permission) bool {
	seen := map[types.ID]struct{}{p.ID: {}}
	for cur := p.ParentID; cur != 0; {
		if _, dup := seen[cur]; dup {
			return false
		}
		seen[cur] = struct{}{}
		parent, ok := byID[cur]
		if !ok {
			return false
		}
		cur = parent.ParentID
	}
	return true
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
	if err := db.From(ctx).Select("id", "dept_id", "status", "must_change_pwd", "pwd_changed_at").First(&user, uid).Error; err != nil {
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

	snap := &Snapshot{
		UserID:        uid,
		DeptID:        user.DeptID,
		MustChangePwd: user.MustChangePwd,
		PwdChangedAt:  user.PwdChangedAt,
	}
	platform := s.tenants.IsPlatform(tid)
	allPerms := false
	roleIDs := make([]types.ID, 0, len(roles))
	for _, r := range roles {
		snap.RoleCodes = append(snap.RoleCodes, r.Code)
		roleIDs = append(roleIDs, r.ID)
		if r.RequireMFA {
			snap.RequireMFA = true
		}
		if r.Code == model.RoleSuperAdmin && platform {
			snap.SuperAdmin = true
		}
		if r.Code == model.RoleTenantAdmin {
			snap.TenantAdmin = true
		}
		if (r.Code == model.RoleSuperAdmin && platform) || r.Code == model.RoleTenantAdmin {
			allPerms = true // 管理员拥有当前租户可见的全部权限
		}
	}

	var mfaRec model.UserMFA
	if err := db.From(ctx).Select("enabled").Where("user_id = ?", uid).First(&mfaRec).Error; err == nil {
		snap.MFAEnabled = mfaRec.Enabled
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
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
	snap.initCodeSet()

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
			snap.HasDeptScope = true
			if snap.DeptID != 0 {
				depts[snap.DeptID] = struct{}{}
			}
		case model.DataScopeDeptAndChild:
			snap.HasDeptAndChildScope = true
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

// GuardTargetUsers 防止越权操作持有更高权限角色（内置角色或超出操作者范围的启用自定义角色）的用户（供 user / role / auth / monitor 复用）。
func GuardTargetUsers(ctx context.Context, userIDs ...types.ID) error {
	ids := types.Unique(userIDs)
	if len(ids) == 0 {
		return nil
	}
	snap := SnapshotFrom(ctx)
	if snap == nil || snap.SuperAdmin {
		return nil
	}
	var codes []string
	if err := db.From(ctx).Model(&model.Role{}).
		Where("builtin = ? AND id IN (?)", true,
			db.From(ctx).Model(&model.UserRole{}).Select("role_id").Where("user_id IN ?", ids),
		).Pluck("code", &codes).Error; err != nil {
		return err
	}
	held := make(map[string]bool, len(snap.RoleCodes))
	for _, c := range snap.RoleCodes {
		held[c] = true
	}
	for _, c := range codes {
		if !held[c] {
			return errs.ErrForbidden.WithMsg("无权操作拥有更高权限角色的用户")
		}
	}
	if !snap.IsTenantAdmin() {
		otherIDs := make([]types.ID, 0, len(ids))
		for _, uid := range ids {
			if uid != snap.UserID {
				otherIDs = append(otherIDs, uid)
			}
		}
		if len(otherIDs) == 0 {
			return nil
		}
		var roles []model.Role
		if err := db.From(ctx).Model(&model.Role{}).
			Where("status = ? AND id IN (?)", model.StatusEnabled,
				db.From(ctx).Model(&model.UserRole{}).Select("role_id").Where("user_id IN ?", otherIDs),
			).Find(&roles).Error; err != nil {
			return err
		}
		for i := range roles {
			if err := CanAssignRole(ctx, &roles[i]); err != nil {
				if errors.Is(err, errs.ErrForbidden) {
					return errs.ErrForbidden.WithMsg("无权操作拥有更高权限角色的用户")
				}
				return err
			}
		}
	}
	return nil
}

// CheckPermIDsSubset 校验待授予权限集是否为当前操作者自身权限集的子集（管理员自动放行）。
func CheckPermIDsSubset(snap *Snapshot, targetPermIDs []types.ID) error {
	if snap == nil || snap.SuperAdmin || snap.IsTenantAdmin() {
		return nil
	}
	held := make(map[types.ID]struct{}, len(snap.PermIDs))
	for _, id := range snap.PermIDs {
		held[id] = struct{}{}
	}
	for _, pid := range targetPermIDs {
		if _, ok := held[pid]; !ok {
			return errs.ErrForbidden.WithMsg("不能分配超出自身权限范围的权限")
		}
	}
	return nil
}

// CheckDataScopeSubset 校验待设置或待分配的数据权限范围是否不超过操作者自身数据范围（管理员与 DataAll 自动放行）。
func CheckDataScopeSubset(ctx context.Context, snap *Snapshot, targetScope string, targetDeptIDs []types.ID) error {
	if snap == nil || snap.SuperAdmin || snap.IsTenantAdmin() || snap.DataAll {
		return nil
	}
	switch targetScope {
	case model.DataScopeAll:
		return errs.ErrForbidden.WithMsg("不能设置超出自身范围的数据权限")
	case model.DataScopeSelf:
		if snap.DataSelf || len(snap.DataDeptIDs) > 0 {
			return nil
		}
		return errs.ErrForbidden.WithMsg("不能设置超出自身范围的数据权限")
	case model.DataScopeDept:
		if (snap.HasDeptScope || snap.HasDeptAndChildScope) && len(snap.DataDeptIDs) > 0 {
			return nil
		}
		return errs.ErrForbidden.WithMsg("不能设置超出自身范围的数据权限")
	case model.DataScopeDeptAndChild:
		if !snap.HasDeptAndChildScope || len(snap.DataDeptIDs) == 0 {
			return errs.ErrForbidden.WithMsg("不能设置超出自身范围的数据权限")
		}
		if db.Ready() {
			var outside int64
			if err := db.From(ctx).Model(&model.Dept{}).
				Where("parent_id IN ? AND id NOT IN ?", snap.DataDeptIDs, snap.DataDeptIDs).
				Count(&outside).Error; err != nil {
				return err
			}
			if outside > 0 {
				return errs.ErrForbidden.WithMsg("不能设置超出自身范围的数据权限")
			}
		}
		return nil
	case model.DataScopeCustom:
		if len(targetDeptIDs) == 0 {
			return nil
		}
		allowed := make(map[types.ID]struct{}, len(snap.DataDeptIDs))
		for _, id := range snap.DataDeptIDs {
			allowed[id] = struct{}{}
		}
		for _, did := range targetDeptIDs {
			if _, ok := allowed[did]; !ok {
				return errs.ErrForbidden.WithMsg("不能设置超出自身范围的数据权限")
			}
		}
		return nil
	default:
		return errs.ErrForbidden.WithMsg("不能设置超出自身范围的数据权限")
	}
}

// CanAssignRole 校验当前操作者是否有权分配/管理目标角色：
// 1. 内置角色仅允许持有该内置角色者（或超管）操作；
// 2. 非超管且非租户管理员操作自定义角色时，目标角色的权限集与数据范围必须不超过操作者自身范围。
func CanAssignRole(ctx context.Context, r *model.Role) error {
	if r == nil {
		return nil
	}
	snap := SnapshotFrom(ctx)
	if snap == nil || snap.SuperAdmin {
		return nil
	}
	if r.Builtin {
		if !snap.HasRole(r.Code) {
			return errs.ErrForbidden.WithMsg("无权分配角色：%s", r.Name)
		}
		return nil
	}
	if snap.IsTenantAdmin() {
		return nil
	}
	var rolePermIDs []types.ID
	if err := db.From(ctx).Model(&model.RolePermission{}).
		Where("role_id = ?", r.ID).
		Pluck("permission_id", &rolePermIDs).Error; err != nil {
		return err
	}
	if err := CheckPermIDsSubset(snap, rolePermIDs); err != nil {
		return errs.ErrForbidden.WithMsg("无权分配角色：%s", r.Name)
	}
	var roleDeptIDs []types.ID
	if r.DataScope == model.DataScopeCustom {
		if err := db.From(ctx).Model(&model.RoleDept{}).
			Where("role_id = ?", r.ID).
			Pluck("dept_id", &roleDeptIDs).Error; err != nil {
			return err
		}
	}
	if err := CheckDataScopeSubset(ctx, snap, r.DataScope, roleDeptIDs); err != nil {
		return errs.ErrForbidden.WithMsg("无权分配角色：%s", r.Name)
	}
	return nil
}
