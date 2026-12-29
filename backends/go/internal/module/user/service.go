package user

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
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
)

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

// scoped 用户查询的基础条件：数据权限（self 范围 = 仅自己）。
func scoped(ctx context.Context) *gorm.DB {
	return db.From(ctx).Model(&model.User{}).Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id"))
}

func (s *Service) List(ctx context.Context, q *ListQuery) ([]UserDTO, int64, error) {
	tx := scoped(ctx).
		Scopes(query.Like(q.Keyword, "sys_user.username", "sys_user.nickname", "sys_user.phone", "sys_user.email")).
		Scopes(query.Eq("sys_user.status", q.Status))
	if q.DeptID != 0 {
		ids, err := perm.DeptAndChildren(ctx, q.DeptID)
		if err != nil {
			return nil, 0, err
		}
		if len(ids) == 0 {
			ids = []types.ID{0} // 部门不存在时返回空结果
		}
		tx = tx.Where("sys_user.dept_id IN ?", ids)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []model.User
	if err := tx.Order("sys_user.created_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&users).Error; err != nil {
		return nil, 0, err
	}
	out, err := s.toDTOs(ctx, users)
	return out, total, err
}

func (s *Service) Get(ctx context.Context, id types.ID) (*UserDTO, error) {
	u, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	out, err := s.toDTOs(ctx, []model.User{*u})
	if err != nil {
		return nil, err
	}
	return &out[0], nil
}

func (s *Service) Create(ctx context.Context, req *CreateRequest) (types.ID, error) {
	var n int64
	if err := db.From(ctx).Model(&model.User{}).Where("username = ?", req.Username).Count(&n).Error; err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, errs.Conflict("用户名 %s 已存在", req.Username)
	}
	if err := s.checkDept(ctx, req.DeptID); err != nil {
		return 0, err
	}
	roleIDs, err := s.checkRoles(ctx, req.RoleIDs)
	if err != nil {
		return 0, err
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return 0, err
	}
	u := &model.User{
		DeptID: req.DeptID, Username: req.Username, PasswordHash: hash, Nickname: req.Nickname,
		Email: req.Email, Phone: req.Phone, Gender: req.Gender, Status: req.Status, Remark: req.Remark,
		CreatedBy: ctxkit.UserID(ctx),
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		return replaceRoles(tx, u.ID, roleIDs)
	})
	if err != nil {
		return 0, err
	}
	s.app.Perm.BumpCurrent(ctx)
	return u.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *UpdateRequest) error {
	u, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := s.guardTarget(ctx, u); err != nil {
		return err
	}
	if id == ctxkit.UserID(ctx) && req.Status != model.StatusEnabled {
		return errs.Biz("不能停用自己")
	}
	if err := s.checkDept(ctx, req.DeptID); err != nil {
		return err
	}
	roleIDs, err := s.checkRoles(ctx, req.RoleIDs)
	if err != nil {
		return err
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{
			"nickname": req.Nickname, "dept_id": req.DeptID, "email": req.Email, "phone": req.Phone,
			"gender": req.Gender, "status": req.Status, "remark": req.Remark,
		}).Error; err != nil {
			return err
		}
		return replaceRoles(tx, id, roleIDs)
	})
	if err != nil {
		return err
	}
	if req.Status != model.StatusEnabled {
		_ = s.app.Session.RevokeUser(ctx, id, 0)
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	if id == ctxkit.UserID(ctx) {
		return errs.Biz("不能删除自己")
	}
	u, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := s.guardTarget(ctx, u); err != nil {
		return err
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.User{}, id).Error
	})
	if err != nil {
		return err
	}
	_ = s.app.Session.RevokeUser(ctx, id, 0)
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) ResetPassword(ctx context.Context, id types.ID, pw string) error {
	u, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := s.guardTarget(ctx, u); err != nil {
		return err
	}
	hash, err := security.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := db.From(ctx).Model(&model.User{}).Where("id = ?", id).Update("password_hash", hash).Error; err != nil {
		return err
	}
	return s.app.Session.RevokeUser(ctx, id, 0)
}

func (s *Service) UpdateStatus(ctx context.Context, id types.ID, status int16) error {
	if id == ctxkit.UserID(ctx) && status != model.StatusEnabled {
		return errs.Biz("不能停用自己")
	}
	u, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := s.guardTarget(ctx, u); err != nil {
		return err
	}
	if err := db.From(ctx).Model(&model.User{}).Where("id = ?", id).Update("status", status).Error; err != nil {
		return err
	}
	if status != model.StatusEnabled {
		_ = s.app.Session.RevokeUser(ctx, id, 0)
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

// load 在数据权限范围内加载用户；范围外视为不存在。
func (s *Service) load(ctx context.Context, id types.ID) (*model.User, error) {
	var u model.User
	if err := scoped(ctx).Where("sys_user.id = ?", id).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("用户")
		}
		return nil, err
	}
	return &u, nil
}

// guardTarget 防止越权：目标用户持有内置角色（如超级管理员）而操作者未持有时，禁止修改。
func (s *Service) guardTarget(ctx context.Context, target *model.User) error {
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && snap.SuperAdmin {
		return nil
	}
	var codes []string
	if err := db.From(ctx).Model(&model.Role{}).
		Where("builtin = ? AND id IN (?)", true, db.From(ctx).Model(&model.UserRole{}).Select("role_id").Where("user_id = ?", target.ID)).
		Pluck("code", &codes).Error; err != nil {
		return err
	}
	if snap == nil {
		return nil
	}
	held := map[string]bool{}
	for _, c := range snap.RoleCodes {
		held[c] = true
	}
	for _, c := range codes {
		if !held[c] {
			return errs.ErrForbidden.WithMsg("无权操作拥有更高权限角色的用户")
		}
	}
	return nil
}

func (s *Service) checkDept(ctx context.Context, deptID types.ID) error {
	if deptID == 0 {
		return nil
	}
	var n int64
	if err := db.From(ctx).Model(&model.Dept{}).Where("id = ?", deptID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.Validation(errs.FieldError{Field: "deptId", Message: "部门不存在"})
	}
	return nil
}

// checkRoles 校验角色存在且启用；内置角色只能由持有该角色的用户分配。
func (s *Service) checkRoles(ctx context.Context, ids []types.ID) ([]types.ID, error) {
	ids = types.Unique(ids)
	if len(ids) == 0 {
		return ids, nil
	}
	var roles []model.Role
	if err := db.From(ctx).Where("id IN ? AND status = ?", ids, model.StatusEnabled).Find(&roles).Error; err != nil {
		return nil, err
	}
	if len(roles) != len(ids) {
		return nil, errs.Validation(errs.FieldError{Field: "roleIds", Message: "包含不存在或已停用的角色"})
	}
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin {
		held := map[string]bool{}
		for _, c := range snap.RoleCodes {
			held[c] = true
		}
		for _, r := range roles {
			if r.Builtin && !held[r.Code] {
				return nil, errs.ErrForbidden.WithMsg("无权分配角色：%s", r.Name)
			}
		}
	}
	return ids, nil
}

func replaceRoles(tx *gorm.DB, userID types.ID, roleIDs []types.ID) error {
	if err := tx.Where("user_id = ?", userID).Delete(&model.UserRole{}).Error; err != nil {
		return err
	}
	if len(roleIDs) == 0 {
		return nil
	}
	rows := make([]model.UserRole, len(roleIDs))
	for i, rid := range roleIDs {
		rows[i] = model.UserRole{UserID: userID, RoleID: rid}
	}
	return tx.Create(&rows).Error
}

func (s *Service) toDTOs(ctx context.Context, users []model.User) ([]UserDTO, error) {
	if len(users) == 0 {
		return []UserDTO{}, nil
	}
	userIDs := make([]types.ID, len(users))
	deptIDs := make([]types.ID, 0, len(users))
	for i, u := range users {
		userIDs[i] = u.ID
		if u.DeptID != 0 {
			deptIDs = append(deptIDs, u.DeptID)
		}
	}
	deptNames := map[types.ID]string{}
	if len(deptIDs) > 0 {
		var depts []model.Dept
		if err := db.From(ctx).Select("id", "name").Where("id IN ?", types.Unique(deptIDs)).Find(&depts).Error; err != nil {
			return nil, err
		}
		for _, d := range depts {
			deptNames[d.ID] = d.Name
		}
	}
	var links []model.UserRole
	if err := db.From(ctx).Where("user_id IN ?", userIDs).Find(&links).Error; err != nil {
		return nil, err
	}
	roleIDs := make([]types.ID, 0, len(links))
	for _, l := range links {
		roleIDs = append(roleIDs, l.RoleID)
	}
	roleByID := map[types.ID]model.Role{}
	if len(roleIDs) > 0 {
		var roles []model.Role
		if err := db.From(ctx).Select("id", "code", "name").Where("id IN ?", types.Unique(roleIDs)).Find(&roles).Error; err != nil {
			return nil, err
		}
		for _, r := range roles {
			roleByID[r.ID] = r
		}
	}
	userRoles := map[types.ID][]RoleOption{}
	for _, l := range links {
		if r, ok := roleByID[l.RoleID]; ok {
			userRoles[l.UserID] = append(userRoles[l.UserID], RoleOption{ID: r.ID, Code: r.Code, Name: r.Name})
		}
	}
	out := make([]UserDTO, len(users))
	for i, u := range users {
		roles := userRoles[u.ID]
		if roles == nil {
			roles = []RoleOption{}
		}
		out[i] = UserDTO{
			ID: u.ID, DeptID: u.DeptID, DeptName: deptNames[u.DeptID], Username: u.Username, Nickname: u.Nickname,
			Email: u.Email, Phone: u.Phone, Avatar: u.Avatar, Gender: u.Gender, Status: u.Status, Remark: u.Remark,
			Roles: roles, LastLoginAt: u.LastLoginAt, LastLoginIP: u.LastLoginIP, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		}
	}
	return out, nil
}
