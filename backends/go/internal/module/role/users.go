package role

import (
	"context"
	"errors"
	"slices"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
)

type RoleUsersQuery struct {
	query.PageQuery
	Keyword  string `form:"keyword"`
	Assigned *bool  `form:"assigned"`
}

type RoleUserDTO struct {
	ID       types.ID `json:"id"`
	Username string   `json:"username"`
	Nickname string   `json:"nickname"`
	DeptName string   `json:"deptName"`
	Phone    string   `json:"phone"`
	Status   int16    `json:"status"`
}

type BatchIDsRequest struct {
	IDs []types.ID `json:"ids" binding:"required,min=1,max=500"`
}

func (s *Service) guardRoleAssign(ctx context.Context, r *model.Role) error {
	if !r.Builtin {
		return nil
	}
	snap := perm.SnapshotFrom(ctx)
	if snap == nil || snap.SuperAdmin {
		return nil
	}
	if snap.HasRole(r.Code) {
		return nil
	}
	return errs.ErrForbidden.WithMsg("无权操作内置角色：%s", r.Name)
}

func (s *Service) ListUsers(ctx context.Context, roleID types.ID, q *RoleUsersQuery) ([]RoleUserDTO, int64, error) {
	var r model.Role
	if err := db.From(ctx).First(&r, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, errs.NotFound("角色")
		}
		return nil, 0, err
	}
	assigned := true
	if q.Assigned != nil {
		assigned = *q.Assigned
	}
	snap := perm.SnapshotFrom(ctx)
	canViewSensitive := snap == nil || snap.SuperAdmin || snap.Has("system:user:viewSensitive")
	selfID := ctxkit.UserID(ctx)

	likeCols := []string{"sys_user.username", "sys_user.nickname"}
	if canViewSensitive {
		likeCols = append(likeCols, "sys_user.phone", "sys_user.email")
	}
	sub := db.From(ctx).Model(&model.UserRole{}).Select("user_id").Where("role_id = ?", roleID)
	tx := db.From(ctx).Model(&model.User{}).
		Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id")).
		Scopes(query.Like(q.Keyword, likeCols...))
	if assigned {
		tx = tx.Where("sys_user.id IN (?)", sub)
	} else {
		tx = tx.Where("sys_user.id NOT IN (?)", sub)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []model.User
	if err := tx.Order("sys_user.id ASC").Scopes(query.Paginate(q.PageQuery)).Find(&users).Error; err != nil {
		return nil, 0, err
	}
	deptIDs := make([]types.ID, 0, len(users))
	for _, u := range users {
		if u.DeptID != 0 {
			deptIDs = append(deptIDs, u.DeptID)
		}
	}
	deptNames := map[types.ID]string{}
	if len(deptIDs) > 0 {
		var depts []model.Dept
		if err := db.From(ctx).Select("id", "name").Where("id IN ?", types.Unique(deptIDs)).Find(&depts).Error; err != nil {
			return nil, 0, err
		}
		for _, d := range depts {
			deptNames[d.ID] = d.Name
		}
	}

	out := make([]RoleUserDTO, len(users))
	for i, u := range users {
		phone := u.Phone
		if !canViewSensitive && u.ID != selfID {
			phone = security.MaskPhone(phone)
		}
		out[i] = RoleUserDTO{
			ID: u.ID, Username: u.Username, Nickname: u.Nickname,
			DeptName: deptNames[u.DeptID], Phone: phone, Status: u.Status,
		}
	}
	return out, total, nil
}

func (s *Service) AssignUsers(ctx context.Context, roleID types.ID, userIDs []types.ID) error {
	var r model.Role
	if err := db.From(ctx).First(&r, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("角色")
		}
		return err
	}
	if r.Status != model.StatusEnabled {
		return errs.Biz("已停用的角色不能分配用户")
	}
	if err := s.guardRoleAssign(ctx, &r); err != nil {
		return err
	}
	if err := perm.CanAssignRole(ctx, &r); err != nil {
		return err
	}
	ids := types.Unique(userIDs)
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin && slices.Contains(ids, ctxkit.UserID(ctx)) {
		return errs.ErrForbidden.WithMsg("不能操作自己的角色分配")
	}
	var validIDs []types.ID
	if err := db.From(ctx).Model(&model.User{}).
		Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id")).
		Where("sys_user.id IN ?", ids).
		Pluck("sys_user.id", &validIDs).Error; err != nil {
		return err
	}
	if len(validIDs) == 0 {
		return nil
	}
	if err := perm.GuardTargetUsers(ctx, validIDs...); err != nil {
		return err
	}
	rows := make([]model.UserRole, len(validIDs))
	for i, uid := range validIDs {
		rows[i] = model.UserRole{UserID: uid, RoleID: roleID}
	}
	if err := db.From(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

func (s *Service) UnassignUsers(ctx context.Context, roleID types.ID, userIDs []types.ID) error {
	var r model.Role
	if err := db.From(ctx).First(&r, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("角色")
		}
		return err
	}
	if err := s.guardRoleAssign(ctx, &r); err != nil {
		return err
	}
	if err := perm.CanAssignRole(ctx, &r); err != nil {
		return err
	}
	ids := types.Unique(userIDs)
	snap := perm.SnapshotFrom(ctx)
	if snap != nil && !snap.SuperAdmin && slices.Contains(ids, ctxkit.UserID(ctx)) {
		return errs.ErrForbidden.WithMsg("不能操作自己的角色分配")
	}
	var validIDs []types.ID
	if err := db.From(ctx).Model(&model.User{}).
		Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id")).
		Where("sys_user.id IN ?", ids).
		Pluck("sys_user.id", &validIDs).Error; err != nil {
		return err
	}
	if len(validIDs) == 0 {
		return nil
	}
	if err := perm.GuardTargetUsers(ctx, validIDs...); err != nil {
		return err
	}
	me := ctxkit.UserID(ctx)
	if r.Builtin {
		for _, uid := range validIDs {
			if uid == me {
				return errs.Biz("不能取消自己的内置管理员角色")
			}
		}
	}
	if err := db.From(ctx).Where("role_id = ? AND user_id IN ?", roleID, validIDs).Delete(&model.UserRole{}).Error; err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	return nil
}

// ---------------- Handler methods ----------------

func (h *Handler) ListUsers(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	q, ok := httpx.PageQuery[RoleUsersQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListUsers(c.Request.Context(), id, q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) AssignUsers(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[BatchIDsRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.AssignUsers(c.Request.Context(), id, req.IDs))
}

func (h *Handler) UnassignUsers(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[BatchIDsRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UnassignUsers(c.Request.Context(), id, req.IDs))
}
