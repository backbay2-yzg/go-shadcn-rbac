package user

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/csvx"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/i18n"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/pkg/validate"
	"rbac/server/internal/service/perm"
)

const (
	maxImportFileSize = 5 << 20 // 5 MiB
	maxImportBodySize = maxImportFileSize + (1 << 20)
	maxImportRows     = 1000
)

type BatchIDsRequest struct {
	IDs []types.ID `json:"ids" binding:"required,min=1,max=500"`
}

type BatchStatusRequest struct {
	IDs    []types.ID `json:"ids" binding:"required,min=1,max=500"`
	Status int16      `json:"status" binding:"required,oneof=1 2"`
}

type ImportErrorItem struct {
	Row      int    `json:"row"`
	Username string `json:"username"`
	Message  string `json:"message"`
}

type ImportReport struct {
	Total     int               `json:"total"`
	Succeeded int               `json:"succeeded"`
	Failed    int               `json:"failed"`
	Errors    []ImportErrorItem `json:"errors"`
}

func (s *Service) ImportTemplate(ctx context.Context) []byte {
	en := i18n.Normalize(ctxkit.Locale(ctx)) == i18n.LocaleEnUS
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	if en {
		_ = w.Write([]string{"username", "nickname", "password", "phone", "email", "status", "remark"})
		_ = w.Write([]string{"jdoe", "John Doe", "Pass1234", "+1-415-555-0100", "jdoe@example.com", "1", "Sample row"})
	} else {
		_ = w.Write([]string{"账号", "昵称", "初始密码", "联系电话", "邮箱", "状态(1启用/2停用)", "备注"})
		_ = w.Write([]string{"zhangsan", "张三", "Pass1234", "13800138000", "zhangsan@example.com", "1", "示例行"})
	}
	w.Flush()
	return buf.Bytes()
}

func validateImportRow(username, nickname, password, phone, email, statusStr, remark string) string {
	if len([]rune(username)) < 2 || len([]rune(username)) > 64 || nickname == "" || len([]rune(nickname)) > 64 || len([]rune(password)) < 6 || len([]rune(password)) > 64 {
		return "账号(2-64位)、昵称(1-64位)和初始密码(6-64位)格式不正确"
	}
	if statusStr != "" && statusStr != "1" && statusStr != "2" {
		return "状态仅支持 1(启用) 或 2(停用)"
	}
	if email != "" {
		if len(email) > 128 {
			return "邮箱长度不能超过 128 位"
		}
		if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
			return "邮箱格式不正确"
		}
	}
	if phone != "" && !validate.IsValidPhone(phone) {
		return "联系电话格式不正确"
	}
	if len([]rune(remark)) > 255 {
		return "备注长度不能超过 255 位"
	}
	return ""
}

func (s *Service) Import(ctx context.Context, r io.Reader, deptID types.ID) (*ImportReport, error) {
	snap := perm.SnapshotFrom(ctx)
	if deptID == 0 && snap != nil && !snap.DataAll {
		deptID = snap.DeptID
	}
	if err := s.checkDept(ctx, deptID, 0, false); err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(io.LimitReader(r, maxImportFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxImportFileSize {
		return nil, errs.Biz("导入文件大小超过 5MB 限制")
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	cr := csv.NewReader(bytes.NewReader(raw))
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, errs.Biz("CSV 文件格式不正确")
	}
	if len(rows) <= 1 {
		return &ImportReport{Errors: []ImportErrorItem{}}, nil
	}
	nonEmpty := 0
	for idx := 1; idx < len(rows); idx++ {
		rec := rows[idx]
		if len(rec) == 0 || strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		nonEmpty++
		if nonEmpty > maxImportRows {
			return nil, errs.Biz("单次最多导入 %d 条记录", maxImportRows)
		}
	}

	loc := ctxkit.Locale(ctx)
	report := &ImportReport{Errors: []ImportErrorItem{}}
	for idx := 1; idx < len(rows); idx++ {
		rec := rows[idx]
		if len(rec) == 0 || strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		report.Total++
		get := func(i int) string {
			if i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		username := get(0)
		nickname := get(1)
		password := get(2)
		phone := get(3)
		email := strings.ToLower(get(4))
		statusStr := get(5)
		remark := get(6)
		status := int16(model.StatusEnabled)
		if statusStr == "2" {
			status = model.StatusDisabled
		}
		if errMsg := validateImportRow(username, nickname, password, phone, email, statusStr, remark); errMsg != "" {
			report.Failed++
			report.Errors = append(report.Errors, ImportErrorItem{
				Row:      idx + 1,
				Username: username,
				Message:  i18n.TranslateMessage(loc, errMsg),
			})
			continue
		}
		emVal, phVal := email, phone
		_, err := s.createInternal(ctx, &CreateRequest{
			Username: username,
			Password: password,
			UpdateRequest: UpdateRequest{
				Nickname: nickname,
				DeptID:   deptID,
				Phone:    &phVal,
				Email:    &emVal,
				Status:   status,
				Remark:   remark,
				RoleIDs:  []types.ID{},
			},
		}, true)
		if err != nil {
			report.Failed++
			var msg string
			var ae *errs.Error
			if errors.As(err, &ae) {
				if len(ae.Fields) > 0 {
					msg = i18n.TranslateMessage(loc, ae.Fields[0].Message)
				} else {
					msg = i18n.TranslateMessage(loc, ae.Message)
				}
			} else {
				slog.Warn("import user row failed", "row", idx+1, "username", username, "error", err)
				msg = i18n.TranslateMessage(loc, "创建用户失败，请检查数据格式")
			}
			report.Errors = append(report.Errors, ImportErrorItem{
				Row:      idx + 1,
				Username: username,
				Message:  msg,
			})
			continue
		}
		report.Succeeded++
	}
	if report.Succeeded > 0 {
		s.app.Perm.BumpCurrent(ctx)
	}
	return report, nil
}

func (s *Service) Export(ctx context.Context, q *ListQuery) ([]byte, error) {
	tx := scoped(ctx).
		Scopes(keywordScope(ctx, q.Keyword)).
		Scopes(query.Eq("sys_user.status", q.Status))
	if q.DeptID != 0 {
		ids, err := perm.DeptAndChildren(ctx, q.DeptID)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			ids = []types.ID{0}
		}
		tx = tx.Where("sys_user.dept_id IN ?", ids)
	}
	if q.PostID != 0 {
		tx = tx.Where("sys_user.id IN (?)", db.From(ctx).Model(&model.UserPost{}).Select("user_id").Where("post_id = ?", q.PostID))
	}
	var users []model.User
	if err := tx.Order("sys_user.created_at DESC").Limit(10000).Find(&users).Error; err != nil {
		return nil, err
	}
	dtos, err := s.toDTOs(ctx, users)
	if err != nil {
		return nil, err
	}
	en := i18n.Normalize(ctxkit.Locale(ctx)) == i18n.LocaleEnUS
	headers := []string{"ID", "账号", "昵称", "部门", "角色", "岗位", "联系电话", "邮箱", "状态", "创建时间 (UTC)"}
	if en {
		headers = []string{"ID", "Username", "Nickname", "Department", "Roles", "Posts", "Phone", "Email", "Status", "Created At (UTC)"}
	}
	rows := make([][]string, len(dtos))
	for i, u := range dtos {
		roleNames := make([]string, len(u.Roles))
		for j, r := range u.Roles {
			roleNames[j] = r.Name
		}
		postNames := make([]string, len(u.Posts))
		for j, p := range u.Posts {
			postNames[j] = p.Name
		}
		st := "启用"
		if u.Status != model.StatusEnabled {
			st = "停用"
		}
		if en {
			if u.Status == model.StatusEnabled {
				st = "Enabled"
			} else {
				st = "Disabled"
			}
		}
		rows[i] = []string{
			u.ID.String(), u.Username, u.Nickname, u.DeptName,
			strings.Join(roleNames, "; "), strings.Join(postNames, "; "),
			u.Phone, u.Email, st, u.CreatedAt.UTC().Format(time.RFC3339),
		}
	}
	return csvx.Encode(headers, rows)
}

func (s *Service) BatchDelete(ctx context.Context, ids []types.ID) error {
	uniq := types.Unique(ids)
	me := ctxkit.UserID(ctx)
	for _, id := range uniq {
		if id == me {
			return errs.Biz("不能删除自己")
		}
		u, err := s.load(ctx, id)
		if err != nil {
			return err
		}
		if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
			return err
		}
	}
	err := db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("user_id IN ?", uniq).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id IN ?", uniq).Delete(&model.UserPost{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id IN ?", uniq).Delete(&model.UserSocial{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id IN ?", uniq).Delete(&model.UserMFA{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", uniq).Delete(&model.User{}).Error
	})
	if err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	for _, id := range uniq {
		if err := s.app.Session.RevokeUser(ctx, id, 0); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) BatchUpdateStatus(ctx context.Context, ids []types.ID, status int16) error {
	uniq := types.Unique(ids)
	me := ctxkit.UserID(ctx)
	for _, id := range uniq {
		if id == me && status != model.StatusEnabled {
			return errs.Biz("不能停用自己")
		}
		u, err := s.load(ctx, id)
		if err != nil {
			return err
		}
		if err := perm.GuardTargetUsers(ctx, u.ID); err != nil {
			return err
		}
	}
	if err := db.Tx(ctx, func(tx *gorm.DB) error {
		return tx.Model(&model.User{}).Where("id IN ?", uniq).Update("status", status).Error
	}); err != nil {
		return err
	}
	s.app.Perm.BumpCurrent(ctx)
	if status != model.StatusEnabled {
		for _, id := range uniq {
			if err := s.app.Session.RevokeUser(ctx, id, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---------------- Handler methods ----------------

func (h *Handler) ImportTemplate(c *gin.Context) {
	data := h.svc.ImportTemplate(c.Request.Context())
	c.Header("Content-Disposition", `attachment; filename="users-import-template.csv"`)
	c.Header("Content-Length", strconv.Itoa(len(data)))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}

func (h *Handler) Import(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBodySize)
	fh, err := c.FormFile("file")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			resp.Fail(c, errs.Biz("导入文件大小超过 5MB 限制"))
			return
		}
		resp.Fail(c, errs.Validation(errs.FieldError{Field: "file", Message: "不能为空"}))
		return
	}
	var deptID types.ID
	if rawDept := strings.TrimSpace(c.PostForm("deptId")); rawDept != "" && rawDept != "0" {
		parsed, err := types.ParseID(rawDept)
		if err != nil {
			resp.Fail(c, errs.Validation(errs.FieldError{Field: "deptId", Message: "ID 格式不正确"}))
			return
		}
		deptID = parsed
	}
	f, err := fh.Open()
	if err != nil {
		resp.Fail(c, err)
		return
	}
	defer f.Close()
	report, err := h.svc.Import(c.Request.Context(), f, deptID)
	httpx.Data(c, report, err)
}

func (h *Handler) Export(c *gin.Context) {
	q, ok := httpx.Query[ListQuery](c)
	if !ok {
		return
	}
	data, err := h.svc.Export(c.Request.Context(), q)
	httpx.CSV(c, "users.csv", data, err)
}

func (h *Handler) BatchDelete(c *gin.Context) {
	req, ok := httpx.JSON[BatchIDsRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.BatchDelete(c.Request.Context(), req.IDs))
}

func (h *Handler) BatchUpdateStatus(c *gin.Context) {
	req, ok := httpx.JSON[BatchStatusRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.BatchUpdateStatus(c.Request.Context(), req.IDs, req.Status))
}
