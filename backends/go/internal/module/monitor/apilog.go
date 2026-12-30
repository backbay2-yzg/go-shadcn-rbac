package monitor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
)

type APILogQuery struct {
	query.PageQuery
	Keyword   string `form:"keyword"`
	Method    string `form:"method"`
	MinStatus int    `form:"minStatus"`
}

type APILogDTO struct {
	ID           types.ID  `json:"id"`
	Username     string    `json:"username"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	StatusCode   int       `json:"statusCode"`
	LatencyMs    int       `json:"latencyMs"`
	IP           string    `json:"ip"`
	UserAgent    string    `json:"userAgent"`
	RequestID    string    `json:"requestId"`
	TraceID      string    `json:"traceId"`
	ErrorMessage string    `json:"errorMessage"`
	CreatedAt    time.Time `json:"createdAt"`
}

type LoginTrendPoint struct {
	Date    string `json:"date"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
}

type DashboardStatsDTO struct {
	UserCount   int64             `json:"userCount"`
	RoleCount   int64             `json:"roleCount"`
	DeptCount   int64             `json:"deptCount"`
	OnlineCount int64             `json:"onlineCount"`
	LoginTrend  []LoginTrendPoint `json:"loginTrend"`
}

func (s *Service) ListAPILogs(ctx context.Context, q *APILogQuery) ([]APILogDTO, int64, error) {
	tx := db.From(ctx).Model(&model.APIAccessLog{}).
		Scopes(query.Like(q.Keyword, "path", "username", "request_id", "trace_id", "ip"))
	if q.Method != "" {
		tx = tx.Where("method = ?", q.Method)
	}
	if q.MinStatus > 0 {
		tx = tx.Where("status_code >= ?", q.MinStatus)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.APIAccessLog
	if err := tx.Order("created_at DESC, id DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]APILogDTO, len(rows))
	for i, r := range rows {
		out[i] = APILogDTO{
			ID:           r.ID,
			Username:     r.Username,
			Method:       r.Method,
			Path:         r.Path,
			StatusCode:   r.StatusCode,
			LatencyMs:    r.LatencyMs,
			IP:           r.IP,
			UserAgent:    r.UserAgent,
			RequestID:    r.RequestID,
			TraceID:      r.TraceID,
			ErrorMessage: r.ErrorMessage,
			CreatedAt:    r.CreatedAt,
		}
	}
	return out, total, nil
}

func (s *Service) DashboardStats(ctx context.Context) (*DashboardStatsDTO, error) {
	var users, roles, depts, online int64
	now := time.Now().UTC()
	snap := perm.SnapshotFrom(ctx)
	uid := ctxkit.UserID(ctx)

	if err := db.From(ctx).Model(&model.User{}).
		Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id")).
		Count(&users).Error; err != nil {
		return nil, err
	}
	if err := db.From(ctx).Model(&model.Role{}).Count(&roles).Error; err != nil {
		return nil, err
	}
	if err := db.From(ctx).Model(&model.Dept{}).Count(&depts).Error; err != nil {
		return nil, err
	}

	onlineTx := db.From(ctx).Model(&model.UserSession{}).
		Where("revoked_at IS NULL AND expires_at > ?", now)
	if snap != nil && !snap.DataAll && !snap.Has("monitor:online:list") {
		onlineTx = onlineTx.Where("user_id = ?", uid)
	}
	if err := onlineTx.Count(&online).Error; err != nil {
		return nil, err
	}

	// 单条标准 ANSI SQL 条件聚合完成 7 日登录趋势统计（1 次查询、1 行返回，PG/MySQL 完全等价）
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -6)
	end := start.AddDate(0, 0, 7)
	scopeSelfLog := snap != nil && !snap.DataAll && !snap.Has("monitor:loginLog:list")

	selectExprs := make([]string, 0, 14)
	args := make([]any, 0, 42)
	for i := 0; i < 7; i++ {
		d0 := start.AddDate(0, 0, i)
		d1 := d0.AddDate(0, 0, 1)
		selectExprs = append(selectExprs,
			fmt.Sprintf("COALESCE(SUM(CASE WHEN created_at >= ? AND created_at < ? AND status = ? THEN 1 ELSE 0 END), 0) AS s%d", i),
			fmt.Sprintf("COALESCE(SUM(CASE WHEN created_at >= ? AND created_at < ? AND status <> ? THEN 1 ELSE 0 END), 0) AS f%d", i),
		)
		args = append(args, d0, d1, model.StatusEnabled, d0, d1, model.StatusEnabled)
	}
	type trendRow struct {
		S0, F0, S1, F1, S2, F2, S3, F3, S4, F4, S5, F5, S6, F6 int64
	}
	var row trendRow
	logTx := db.From(ctx).Model(&model.LoginLog{}).
		Select(strings.Join(selectExprs, ", "), args...).
		Where("created_at >= ? AND created_at < ?", start, end)
	if scopeSelfLog {
		logTx = logTx.Where("user_id = ?", uid)
	}
	if err := logTx.Scan(&row).Error; err != nil {
		return nil, err
	}
	succ := [7]int64{row.S0, row.S1, row.S2, row.S3, row.S4, row.S5, row.S6}
	fail := [7]int64{row.F0, row.F1, row.F2, row.F3, row.F4, row.F5, row.F6}
	trend := make([]LoginTrendPoint, 7)
	for i := 0; i < 7; i++ {
		trend[i] = LoginTrendPoint{
			Date:    start.AddDate(0, 0, i).Format("2006-01-02"),
			Success: succ[i],
			Failed:  fail[i],
		}
	}

	return &DashboardStatsDTO{
		UserCount:   users,
		RoleCount:   roles,
		DeptCount:   depts,
		OnlineCount: online,
		LoginTrend:  trend,
	}, nil
}

func (h *Handler) ListAPILogs(c *gin.Context) {
	q, ok := httpx.PageQuery[APILogQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListAPILogs(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) DashboardStats(c *gin.Context) {
	out, err := h.svc.DashboardStats(c.Request.Context())
	httpx.Data(c, out, err)
}
