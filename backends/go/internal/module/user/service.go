package user

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/module/file"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/pkg/validate"
	"rbac/server/internal/service/perm"
)

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

// scoped 用户查询的基础条件：数据权限（self 范围 = 仅自己）。
func scoped(ctx context.Context) *gorm.DB {
	return db.From(ctx).Model(&model.User{}).Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id"))
}

func keywordScope(ctx context.Context, keyword string) func(*gorm.DB) *gorm.DB {
	snap := perm.SnapshotFrom(ctx)
	canViewSensitive := snap == nil || snap.SuperAdmin || snap.Has("system:user:viewSensitive")
	if canViewSensitive {
		return query.Like(keyword, "sys_user.username", "sys_user.nickname", "sys_user.phone", "sys_user.email")
	}
	return query.Like(keyword, "sys_user.username", "sys_user.nickname")
}

// CheckContactUnique 校验当前租户内非空邮箱（规范化小写）与非空手机号唯一性（供 user 与 auth 模块复用）。
func CheckContactUnique(ctx context.Context, email, phone string, exceptUserID types.ID) error {
	return CheckContactUniqueTx(db.From(ctx), email, phone, exceptUserID)
}

// CheckContactUniqueTx 在指定 DB/事务句柄上校验当前租户内非空邮箱与非空手机号唯一性，消除并发 TOCTOU 竞态。
func CheckContactUniqueTx(tx *gorm.DB, email, phone string, exceptUserID types.ID) error {
	email = strings.ToLower(strings.TrimSpace(email))
	phone = strings.TrimSpace(phone)
	if email != "" {
		q := tx.Session(&gorm.Session{}).Model(&model.User{}).Where("email = ?", email)
		if exceptUserID != 0 {
			q = q.Where("id <> ?", exceptUserID)
		}
		var n int64
		if err := q.Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return errs.Conflict("邮箱 %s 已存在", email)
		}
	}
	if phone != "" {
		q := tx.Session(&gorm.Session{}).Model(&model.User{}).Where("phone = ?", phone)
		if exceptUserID != 0 {
			q = q.Where("id <> ?", exceptUserID)
		}
		var n int64
		if err := q.Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return errs.Conflict("手机号 %s 已存在", phone)
		}
	}
	return nil
}

func normalizeAndValidateEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", nil
	}
	if len(email) > 128 {
		return "", errs.Validation(errs.FieldError{Field: "email", Message: "邮箱长度不能超过 128 位"})
	}
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		return "", errs.Validation(errs.FieldError{Field: "email", Message: "邮箱格式不正确"})
	}
	return email, nil
}

func normalizeAndValidatePhone(raw string) (string, error) {
	phone := strings.TrimSpace(raw)
	if phone == "" {
		return "", nil
	}
	if !validate.IsValidPhone(phone) {
		return "", errs.Validation(errs.FieldError{Field: "phone", Message: "联系电话格式不正确"})
	}
	return phone, nil
}

func loginFailKey(tid types.ID, username string) string {
	return "login:fail:" + tid.String() + ":" + strings.ToLower(strings.TrimSpace(username))
}

func (s *Service) List(ctx context.Context, q *ListQuery) ([]UserDTO, int64, error) {
	tx := scoped(ctx).
		Scopes(keywordScope(ctx, q.Keyword)).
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
	if q.PostID != 0 {
		tx = tx.Where("sys_user.id IN (?)", db.From(ctx).Model(&model.UserPost{}).Select("user_id").Where("post_id = ?", q.PostID))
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
	return s.createInternal(ctx, req, false)
}

func (s *Service) createInternal(ctx context.Context, req *CreateRequest, skipBump bool) (types.ID, error) {
	var n int64
	if err := db.From(ctx).Model(&model.User{}).Where("username = ?", req.Username).Count(&n).Error; err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, errs.Conflict("用户名 %s 已存在", req.Username)
	}
	var rawEmail, rawPhone string
	if req.Email != nil {
		rawEmail = *req.Email
	}
	if req.Phone != nil {
		rawPhone = *req.Phone
	}
	email, err := normalizeAndValidateEmail(rawEmail)
	if err != nil {
		return 0, err
	}
	phone, err := normalizeAndValidatePhone(rawPhone)
	if err != nil {
		return 0, err
	}
	if err := CheckContactUnique(ctx, email, phone, 0); err != nil {
		return 0, err
	}
	if err := s.checkDept(ctx, req.DeptID, 0, false); err != nil {
		return 0, err
	}
	roleIDs, err := s.checkRoles(ctx, req.RoleIDs)
	if err != nil {
		return 0, err
	}
	postIDs, err := s.checkPosts(ctx, req.PostIDs)
	if err != nil {
		return 0, err
	}
	if msg := security.ValidatePassword(req.Password, s.app.Configs.PasswordPolicy(ctx)); msg != "" {
		return 0, errs.Validation(errs.FieldError{Field: "password", Message: msg})
	}
	// 在进入事务行锁之前完成耗时的 bcrypt 计算
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	u := &model.User{
		DeptID: req.DeptID, Username: req.Username, PasswordHash: hash, Nickname: req.Nickname,
		Email: email, Phone: phone, Gender: req.Gender, Status: req.Status, Remark: req.Remark,
		PwdChangedAt: &now, CreatedBy: ctxkit.UserID(ctx),
	}
	if req.Locale != nil {
		u.Locale = *req.Locale
	}
	if req.Timezone != nil {
		u.Timezone = *req.Timezone
	}
	tid := ctxkit.MustTenantID(ctx)
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := s.app.Tenants.CheckAndLockUserQuotaTx(ctx, tx, tid); err != nil {
			return err
		}
		if err := CheckContactUniqueTx(tx, email, phone, 0); err != nil {
			return err
		}
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.UserPasswordHistory{
			ID: idgen.Next(), UserID: u.ID, PasswordHash: hash, CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		if err := replaceRoles(tx, u.ID, roleIDs); err != nil {
			return err
		}
		return replacePosts(tx, u.ID, postIDs)
	})
	if err != nil {
		return 0, err
	}
	if !skipBump {
		s.app.Perm.BumpCurrent(ctx)
	}
	return u.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *UpdateRequest) error {
	u, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
		return err
	}
	if id == ctxkit.UserID(ctx) && req.Status != model.StatusEnabled {
		return errs.Biz("不能停用自己")
	}
	if err := s.checkDept(ctx, req.DeptID, u.DeptID, true); err != nil {
		return err
	}
	roleIDs, err := s.checkRoles(ctx, req.RoleIDs)
	if err != nil {
		return err
	}
	if id == ctxkit.UserID(ctx) {
		if err := s.guardSelfUpdate(ctx, u, req.DeptID, roleIDs); err != nil {
			return err
		}
	}
	postIDs, err := s.checkPosts(ctx, req.PostIDs)
	if err != nil {
		return err
	}
	snap := perm.SnapshotFrom(ctx)
	canViewSensitive := snap == nil || snap.SuperAdmin || snap.Has("system:user:viewSensitive") || id == ctxkit.UserID(ctx)
	updates := map[string]any{
		"nickname": req.Nickname, "dept_id": req.DeptID,
		"gender": req.Gender, "status": req.Status, "remark": req.Remark,
	}
	var checkEmail, checkPhone string
	if !canViewSensitive {
		if req.Email != nil {
			v := strings.TrimSpace(*req.Email)
			if v != "" && v != security.MaskEmail(u.Email) {
				return errs.ErrForbidden.WithMsg("无权修改该用户的敏感联系方式")
			}
		}
		if req.Phone != nil {
			v := strings.TrimSpace(*req.Phone)
			if v != "" && v != security.MaskPhone(u.Phone) {
				return errs.ErrForbidden.WithMsg("无权修改该用户的敏感联系方式")
			}
		}
	} else {
		if req.Email != nil {
			em, err := normalizeAndValidateEmail(*req.Email)
			if err != nil {
				return err
			}
			updates["email"] = em
			checkEmail = em
		}
		if req.Phone != nil {
			ph, err := normalizeAndValidatePhone(*req.Phone)
			if err != nil {
				return err
			}
			updates["phone"] = ph
			checkPhone = ph
		}
	}
	if req.Locale != nil {
		updates["locale"] = *req.Locale
	}
	if req.Timezone != nil {
		updates["timezone"] = *req.Timezone
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if checkEmail != "" || checkPhone != "" {
			if err := CheckContactUniqueTx(tx, checkEmail, checkPhone, id); err != nil {
				return err
			}
		}
		if err := tx.Model(&model.User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		if err := replaceRoles(tx, id, roleIDs); err != nil {
			return err
		}
		if req.PostIDs != nil {
			return replacePosts(tx, id, postIDs)
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	if req.Status != model.StatusEnabled {
		return s.app.Session.RevokeUser(ctx, id, 0)
	}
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
	if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
		return err
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&model.UserPost{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&model.UserSocial{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&model.UserMFA{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.User{}, id).Error
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return s.app.Session.RevokeUser(ctx, id, 0)
}

func (s *Service) ResetPassword(ctx context.Context, id types.ID, pw string) error {
	u, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
		return err
	}
	if msg := security.ValidatePassword(pw, s.app.Configs.PasswordPolicy(ctx)); msg != "" {
		return errs.Validation(errs.FieldError{Field: "password", Message: msg})
	}
	hash, err := security.HashPassword(pw)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{
			"password_hash":   hash,
			"pwd_changed_at":  now,
			"must_change_pwd": true,
		}).Error; err != nil {
			return err
		}
		return tx.Create(&model.UserPasswordHistory{
			ID: idgen.Next(), UserID: id, PasswordHash: hash, CreatedAt: now,
		}).Error
	})
	if err != nil {
		return err
	}
	_ = s.app.Cache.Del(ctx, loginFailKey(ctxkit.MustTenantID(ctx), u.Username))
	s.app.Perm.BumpCurrent(ctx)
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
	if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
		return err
	}
	if err := db.From(ctx).Model(&model.User{}).Where("id = ?", id).Update("status", status).Error; err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	if status != model.StatusEnabled {
		return s.app.Session.RevokeUser(ctx, id, 0)
	}
	return nil
}

// Unlock 清除该用户的登录失败锁定缓存。
func (s *Service) Unlock(ctx context.Context, id types.ID) error {
	u, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
		return err
	}
	return s.app.Cache.Del(ctx, loginFailKey(ctxkit.MustTenantID(ctx), u.Username))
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

func (s *Service) guardSelfUpdate(ctx context.Context, self *model.User, newDeptID types.ID, newRoleIDs []types.ID) error {
	var curRoleIDs []types.ID
	if err := db.From(ctx).Model(&model.UserRole{}).Where("user_id = ?", self.ID).Pluck("role_id", &curRoleIDs).Error; err != nil {
		return err
	}
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin {
		if newDeptID != self.DeptID || !sameIDSet(curRoleIDs, newRoleIDs) {
			return errs.ErrForbidden.WithMsg("不能修改自己的部门或角色")
		}
	}
	// 防止包括超级管理员在内的用户误移除自己持有的内置管理员角色
	if len(curRoleIDs) > 0 {
		var builtinIDs []types.ID
		if err := db.From(ctx).Model(&model.Role{}).
			Where("builtin = ? AND id IN ?", true, curRoleIDs).
			Pluck("id", &builtinIDs).Error; err != nil {
			return err
		}
		nextSet := make(map[types.ID]bool, len(newRoleIDs))
		for _, rid := range newRoleIDs {
			nextSet[rid] = true
		}
		for _, bid := range builtinIDs {
			if !nextSet[bid] {
				return errs.Biz("不能移除自己的内置管理员角色")
			}
		}
	}
	return nil
}

func sameIDSet(a, b []types.ID) bool {
	ua, ub := types.Unique(a), types.Unique(b)
	if len(ua) != len(ub) {
		return false
	}
	set := make(map[types.ID]struct{}, len(ua))
	for _, id := range ua {
		set[id] = struct{}{}
	}
	for _, id := range ub {
		if _, ok := set[id]; !ok {
			return false
		}
	}
	return true
}

func (s *Service) checkDept(ctx context.Context, deptID, currentDeptID types.ID, isUpdate bool) error {
	snap := perm.SnapshotFrom(ctx)
	if deptID == 0 {
		if snap != nil && !snap.DataAll && (!isUpdate || deptID != currentDeptID) {
			return errs.ErrForbidden.WithMsg("无权将用户分配到数据范围之外的部门")
		}
		return nil
	}
	var d model.Dept
	if err := db.From(ctx).Select("id", "status").First(&d, deptID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.Validation(errs.FieldError{Field: "deptId", Message: "部门不存在"})
		}
		return err
	}
	if (!isUpdate || deptID != currentDeptID) && d.Status != model.StatusEnabled {
		return errs.Validation(errs.FieldError{Field: "deptId", Message: "部门已停用，不能分配用户"})
	}
	if snap != nil && !snap.DataAll && (!isUpdate || deptID != currentDeptID) && !slices.Contains(snap.DataDeptIDs, deptID) {
		return errs.ErrForbidden.WithMsg("无权将用户分配到数据范围之外的部门")
	}
	return nil
}

// checkRoles 校验角色存在且启用；操作者必须具备分配目标角色的边界（内置角色持有校验 + 非管理员权限/数据范围子集校验）。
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
	for i := range roles {
		if err := perm.CanAssignRole(ctx, &roles[i]); err != nil {
			return nil, err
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

func (s *Service) checkPosts(ctx context.Context, ids []types.ID) ([]types.ID, error) {
	ids = types.Unique(ids)
	if len(ids) == 0 {
		return ids, nil
	}
	var count int64
	if err := db.From(ctx).Model(&model.Post{}).Where("id IN ? AND status = ?", ids, model.StatusEnabled).Count(&count).Error; err != nil {
		return nil, err
	}
	if int(count) != len(ids) {
		return nil, errs.Validation(errs.FieldError{Field: "postIds", Message: "包含不存在或已停用的岗位"})
	}
	return ids, nil
}

func replacePosts(tx *gorm.DB, userID types.ID, postIDs []types.ID) error {
	if err := tx.Where("user_id = ?", userID).Delete(&model.UserPost{}).Error; err != nil {
		return err
	}
	if len(postIDs) == 0 {
		return nil
	}
	rows := make([]model.UserPost, len(postIDs))
	for i, pid := range postIDs {
		rows[i] = model.UserPost{UserID: userID, PostID: pid}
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
	var postLinks []model.UserPost
	if err := db.From(ctx).Where("user_id IN ?", userIDs).Find(&postLinks).Error; err != nil {
		return nil, err
	}
	postIDs := make([]types.ID, 0, len(postLinks))
	for _, l := range postLinks {
		postIDs = append(postIDs, l.PostID)
	}
	postByID := map[types.ID]model.Post{}
	if len(postIDs) > 0 {
		var posts []model.Post
		if err := db.From(ctx).Select("id", "code", "name").Where("id IN ?", types.Unique(postIDs)).Find(&posts).Error; err != nil {
			return nil, err
		}
		for _, p := range posts {
			postByID[p.ID] = p
		}
	}
	userPosts := map[types.ID][]PostOption{}
	for _, l := range postLinks {
		if p, ok := postByID[l.PostID]; ok {
			userPosts[l.UserID] = append(userPosts[l.UserID], PostOption{ID: p.ID, Code: p.Code, Name: p.Name})
		}
	}
	snap := perm.SnapshotFrom(ctx)
	canViewSensitive := snap == nil || snap.SuperAdmin || snap.Has("system:user:viewSensitive")
	selfID := ctxkit.UserID(ctx)
	var fsvc *file.Service

	out := make([]UserDTO, len(users))
	for i, u := range users {
		roles := userRoles[u.ID]
		if roles == nil {
			roles = []RoleOption{}
		}
		posts := userPosts[u.ID]
		if posts == nil {
			posts = []PostOption{}
		}
		email, phone := u.Email, u.Phone
		if !canViewSensitive && u.ID != selfID {
			email = security.MaskEmail(email)
			phone = security.MaskPhone(phone)
		}
		avatar := u.Avatar
		if strings.HasPrefix(avatar, "file:") {
			if fsvc == nil {
				fsvc = file.NewService(s.app)
			}
			avatar = fsvc.ResolveAvatarURL(ctx, avatar)
		}
		out[i] = UserDTO{
			ID: u.ID, DeptID: u.DeptID, DeptName: deptNames[u.DeptID], Username: u.Username, Nickname: u.Nickname,
			Email: email, Phone: phone, Avatar: avatar, Gender: u.Gender, Locale: u.Locale, Timezone: u.Timezone,
			Status: u.Status, Remark: u.Remark,
			Roles: roles, Posts: posts, LastLoginAt: u.LastLoginAt, LastLoginIP: u.LastLoginIP, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		}
	}
	return out, nil
}
