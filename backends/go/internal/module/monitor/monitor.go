package monitor

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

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
	var n int64
	if err := db.From(ctx).Model(&model.UserSession{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.NotFound("会话")
	}
	return s.app.Session.Revoke(ctx, id)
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
