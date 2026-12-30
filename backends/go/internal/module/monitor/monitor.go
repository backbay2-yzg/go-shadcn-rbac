package monitor

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/csvx"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/i18n"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
	"rbac/server/internal/service/sse"
)

const maxExportRows = 10000

type BatchIDsRequest struct {
	IDs []types.ID `json:"ids" binding:"required,min=1,max=500"`
}

// ---------------- DTO ----------------

type SessionQuery struct {
	query.PageQuery
	Username string `form:"username"`
}

type SessionDTO struct {
	ID           types.ID  `json:"id"`
	UserID       types.ID  `json:"userId"`
	Username     string    `json:"username"`
	IP           string    `json:"ip"`
	UserAgent    string    `json:"userAgent"`
	CreatedAt    time.Time `json:"createdAt"`
	LastActiveAt time.Time `json:"lastActiveAt"`
	ExpiresAt    time.Time `json:"expiresAt"`
	Current      bool      `json:"current"`
}

type LoginLogQuery struct {
	query.PageQuery
	Username string `form:"username"`
	Status   int16  `form:"status" binding:"omitempty,oneof=1 2"`
}

type LoginLogDTO struct {
	ID        types.ID  `json:"id"`
	Username  string    `json:"username"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	Status    int16     `json:"status"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type OperationLogQuery struct {
	query.PageQuery
	Username string `form:"username"`
	Keyword  string `form:"keyword"`
}

type OperationLogDTO struct {
	ID           types.ID  `json:"id"`
	Username     string    `json:"username"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	Operation    string    `json:"operation"`
	Permission   string    `json:"permission"`
	StatusCode   int       `json:"statusCode"`
	BizCode      int       `json:"bizCode"`
	LatencyMs    int       `json:"latencyMs"`
	IP           string    `json:"ip"`
	UserAgent    string    `json:"userAgent"`
	RequestBody  *string   `json:"requestBody"`
	ErrorMessage string    `json:"errorMessage"`
	CreatedAt    time.Time `json:"createdAt"`
}

// ---------------- Service ----------------

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) ListSessions(ctx context.Context, q *SessionQuery) ([]SessionDTO, int64, error) {
	tx := db.From(ctx).Model(&model.UserSession{}).
		Where("revoked_at IS NULL AND expires_at > ?", time.Now().UTC()).
		Scopes(query.Like(q.Username, "username"))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.UserSession
	if err := tx.Order("last_active_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	current := ctxkit.IdentityFrom(ctx).SessionID
	out := make([]SessionDTO, len(rows))
	for i, r := range rows {
		out[i] = SessionDTO{ID: r.ID, UserID: r.UserID, Username: r.Username, IP: r.IP, UserAgent: r.UserAgent,
			CreatedAt: r.CreatedAt, LastActiveAt: r.LastActiveAt, ExpiresAt: r.ExpiresAt, Current: r.ID == current}
	}
	return out, total, nil
}

func (s *Service) Kick(ctx context.Context, id types.ID) error {
	if id == ctxkit.IdentityFrom(ctx).SessionID {
		return errs.Biz("不能强制下线当前会话，请使用退出登录")
	}
	var sess model.UserSession
	if err := db.From(ctx).Select("id", "user_id").Where("id = ?", id).First(&sess).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("会话")
		}
		return err
	}
	if err := perm.GuardTargetUsers(ctx, sess.UserID); err != nil {
		return err
	}
	if err := s.app.Session.Revoke(ctx, id); err != nil {
		return err
	}
	if s.app.SSE != nil {
		s.app.SSE.PublishSession(ctxkit.MustTenantID(ctx), id, sse.Event{
			Type:    "kick",
			Payload: map[string]any{"sessionId": id},
		})
	}
	return nil
}

func (s *Service) ListLoginLogs(ctx context.Context, q *LoginLogQuery) ([]LoginLogDTO, int64, error) {
	tx := db.From(ctx).Model(&model.LoginLog{}).
		Scopes(query.Like(q.Username, "username"), query.Eq("status", q.Status))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.LoginLog
	if err := tx.Order("created_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]LoginLogDTO, len(rows))
	for i, r := range rows {
		out[i] = LoginLogDTO{ID: r.ID, Username: r.Username, IP: r.IP, UserAgent: r.UserAgent,
			Status: r.Status, Message: r.Message, CreatedAt: r.CreatedAt}
	}
	return out, total, nil
}

func (s *Service) ListOperationLogs(ctx context.Context, q *OperationLogQuery) ([]OperationLogDTO, int64, error) {
	tx := db.From(ctx).Model(&model.OperationLog{}).
		Scopes(query.Like(q.Username, "username"), query.Like(q.Keyword, "path", "operation", "permission"))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.OperationLog
	if err := tx.Order("created_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]OperationLogDTO, len(rows))
	for i, r := range rows {
		out[i] = OperationLogDTO{ID: r.ID, Username: r.Username, Method: r.Method, Path: r.Path, Operation: r.Operation,
			Permission: r.Permission, StatusCode: r.StatusCode, BizCode: r.BizCode, LatencyMs: r.LatencyMs, IP: r.IP,
			UserAgent: r.UserAgent, RequestBody: r.RequestBody, ErrorMessage: r.ErrorMessage, CreatedAt: r.CreatedAt}
	}
	return out, total, nil
}

func (s *Service) ExportLoginLogs(ctx context.Context, q *LoginLogQuery) ([]byte, error) {
	var rows []model.LoginLog
	if err := db.From(ctx).Model(&model.LoginLog{}).
		Scopes(query.Like(q.Username, "username"), query.Eq("status", q.Status)).
		Order("created_at DESC").Limit(maxExportRows).Find(&rows).Error; err != nil {
		return nil, err
	}
	en := i18n.Normalize(ctxkit.Locale(ctx)) == i18n.LocaleEnUS
	headers := []string{"ID", "账号", "结果", "说明", "IP", "User-Agent", "时间 (UTC)"}
	if en {
		headers = []string{"ID", "Username", "Result", "Message", "IP", "User-Agent", "Time (UTC)"}
	}
	dataRows := make([][]string, len(rows))
	for i, r := range rows {
		resText := "成功"
		if r.Status != model.StatusEnabled {
			resText = "失败"
		}
		if en {
			if r.Status == model.StatusEnabled {
				resText = "Success"
			} else {
				resText = "Failed"
			}
		}
		dataRows[i] = []string{
			r.ID.String(), r.Username, resText, r.Message,
			r.IP, r.UserAgent, r.CreatedAt.UTC().Format(time.RFC3339),
		}
	}
	return csvx.Encode(headers, dataRows)
}

func (s *Service) BatchDeleteLoginLogs(ctx context.Context, ids []types.ID) error {
	return db.From(ctx).Where("id IN ?", types.Unique(ids)).Delete(&model.LoginLog{}).Error
}

func (s *Service) ClearLoginLogs(ctx context.Context) error {
	return db.From(ctx).Where("1 = 1").Delete(&model.LoginLog{}).Error
}

func (s *Service) ExportOperationLogs(ctx context.Context, q *OperationLogQuery) ([]byte, error) {
	var rows []model.OperationLog
	if err := db.From(ctx).Model(&model.OperationLog{}).
		Scopes(query.Like(q.Username, "username"), query.Like(q.Keyword, "path", "operation", "permission")).
		Order("created_at DESC").Limit(maxExportRows).Find(&rows).Error; err != nil {
		return nil, err
	}
	en := i18n.Normalize(ctxkit.Locale(ctx)) == i18n.LocaleEnUS
	headers := []string{"ID", "操作人", "方法", "路径", "操作", "HTTP 状态", "业务码", "耗时 (ms)", "IP", "错误信息", "时间 (UTC)"}
	if en {
		headers = []string{"ID", "Operator", "Method", "Path", "Operation", "HTTP Status", "Biz Code", "Latency (ms)", "IP", "Error", "Time (UTC)"}
	}
	dataRows := make([][]string, len(rows))
	for i, r := range rows {
		dataRows[i] = []string{
			r.ID.String(), r.Username, r.Method, r.Path, r.Operation,
			strconv.Itoa(r.StatusCode), strconv.Itoa(r.BizCode), strconv.Itoa(r.LatencyMs),
			r.IP, r.ErrorMessage, r.CreatedAt.UTC().Format(time.RFC3339),
		}
	}
	return csvx.Encode(headers, dataRows)
}

func (s *Service) BatchDeleteOperationLogs(ctx context.Context, ids []types.ID) error {
	return db.From(ctx).Where("id IN ?", types.Unique(ids)).Delete(&model.OperationLog{}).Error
}

func (s *Service) ClearOperationLogs(ctx context.Context) error {
	return db.From(ctx).Where("1 = 1").Delete(&model.OperationLog{}).Error
}

// PurgeLogsResult 日志清理结果统计。
type PurgeLogsResult struct {
	Login     int64
	Operation int64
	API       int64
	Notify    int64
	Job       int64
}

// PurgeExpiredLogs 按保留天数清理全平台过期登录、操作、API、通知与定时任务日志（供定时任务调用）。
func PurgeExpiredLogs(ctx context.Context, retentionDays int) (PurgeLogsResult, error) {
	var res PurgeLogsResult
	if retentionDays <= 0 {
		return res, nil
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	// 平台级后台维护任务，跨租户清理过期日志
	sctx := ctxkit.SkipTenant(ctx)
	r1 := db.From(sctx).Where("created_at < ?", cutoff).Delete(&model.LoginLog{})
	if r1.Error != nil {
		return res, r1.Error
	}
	res.Login = r1.RowsAffected

	r2 := db.From(sctx).Where("created_at < ?", cutoff).Delete(&model.OperationLog{})
	if r2.Error != nil {
		return res, r2.Error
	}
	res.Operation = r2.RowsAffected

	r3 := db.From(sctx).Where("created_at < ?", cutoff).Delete(&model.APIAccessLog{})
	if r3.Error != nil {
		return res, r3.Error
	}
	res.API = r3.RowsAffected

	r4 := db.From(sctx).Where("created_at < ?", cutoff).Delete(&model.NotifyLog{})
	if r4.Error != nil {
		return res, r4.Error
	}
	res.Notify = r4.RowsAffected

	r5 := db.From(ctx).Where("started_at < ?", cutoff).Delete(&model.SysJobLog{})
	if r5.Error != nil {
		return res, r5.Error
	}
	res.Job = r5.RowsAffected
	return res, nil
}

// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) ListSessions(c *gin.Context) {
	q, ok := httpx.PageQuery[SessionQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListSessions(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) Kick(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Kick(c.Request.Context(), id))
}

func (h *Handler) ListLoginLogs(c *gin.Context) {
	q, ok := httpx.PageQuery[LoginLogQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListLoginLogs(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) ListOperationLogs(c *gin.Context) {
	q, ok := httpx.PageQuery[OperationLogQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListOperationLogs(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) ExportLoginLogs(c *gin.Context) {
	q, ok := httpx.Query[LoginLogQuery](c)
	if !ok {
		return
	}
	data, err := h.svc.ExportLoginLogs(c.Request.Context(), q)
	httpx.CSV(c, "login-logs.csv", data, err)
}

func (h *Handler) BatchDeleteLoginLogs(c *gin.Context) {
	req, ok := httpx.JSON[BatchIDsRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.BatchDeleteLoginLogs(c.Request.Context(), req.IDs))
}

func (h *Handler) ClearLoginLogs(c *gin.Context) {
	httpx.Done(c, h.svc.ClearLoginLogs(c.Request.Context()))
}

func (h *Handler) ExportOperationLogs(c *gin.Context) {
	q, ok := httpx.Query[OperationLogQuery](c)
	if !ok {
		return
	}
	data, err := h.svc.ExportOperationLogs(c.Request.Context(), q)
	httpx.CSV(c, "operation-logs.csv", data, err)
}

func (h *Handler) BatchDeleteOperationLogs(c *gin.Context) {
	req, ok := httpx.JSON[BatchIDsRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.BatchDeleteOperationLogs(c.Request.Context(), req.IDs))
}

func (h *Handler) ClearOperationLogs(c *gin.Context) {
	httpx.Done(c, h.svc.ClearOperationLogs(c.Request.Context()))
}
