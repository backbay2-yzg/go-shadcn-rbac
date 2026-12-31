package job

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/module/message"
	"rbac/server/internal/module/monitor"
	"rbac/server/internal/pkg/cron"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

// HandlerFunc 注册式安全任务处理器签名（禁止任意反射执行）。
type HandlerFunc func(ctx context.Context, a *app.App, param string) (string, error)

type registeredHandler struct {
	Name        string
	Description string
	Fn          HandlerFunc
}

var (
	regMu    sync.RWMutex
	registry = map[string]registeredHandler{}
)

// Register 注册安全任务处理器（供模块初始化时扩展）。
func Register(name, description string, fn HandlerFunc) {
	regMu.Lock()
	defer regMu.Unlock()
	registry[name] = registeredHandler{Name: name, Description: description, Fn: fn}
}

// Unregister 移除指定任务处理器（供测试清理全局注册表）。
func Unregister(name string) {
	regMu.Lock()
	defer regMu.Unlock()
	delete(registry, name)
}

func init() {
	Register("log.cleanup", "Purge expired login, operation, api, notify and job logs according to audit.log.retentionDays", func(ctx context.Context, a *app.App, param string) (string, error) {
		days := 90
		if a != nil && a.Configs != nil {
			days = a.Configs.Int(ctxkit.WithTenant(ctx, a.Tenants.DefaultID()), "audit.log.retentionDays", 90)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(param)); err == nil && v > 0 {
			days = v
		}
		res, err := monitor.PurgeExpiredLogs(ctx, days)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("retentionDays=%d, login=%d, operation=%d, api=%d, notify=%d, job=%d",
			days, res.Login, res.Operation, res.API, res.Notify, res.Job), nil
	})

	Register("session.cleanup", "Delete expired or revoked user sessions across all tenants", func(ctx context.Context, _ *app.App, _ string) (string, error) {
		now := time.Now().UTC()
		// 平台级跨租户清理已过期或已吊销会话
		res := db.From(ctxkit.SkipTenant(ctx)).
			Where("expires_at < ? OR revoked_at IS NOT NULL", now).
			Delete(&model.UserSession{})
		if res.Error != nil {
			return "", res.Error
		}
		return fmt.Sprintf("sessionsDeleted=%d", res.RowsAffected), nil
	})

	Register("tenant.expire", "Disable expired active tenants and revoke their online sessions", func(ctx context.Context, a *app.App, _ string) (string, error) {
		now := time.Now().UTC()
		var expired []model.Tenant
		if err := db.From(ctx).
			Where("id <> ? AND status = ? AND expire_at IS NOT NULL AND expire_at < ?", a.Tenants.DefaultID(), model.StatusEnabled, now).
			Find(&expired).Error; err != nil {
			return "", err
		}
		disabled := 0
		for _, t := range expired {
			if err := db.From(ctx).Model(&model.Tenant{}).Where("id = ?", t.ID).Update("status", model.StatusDisabled).Error; err != nil {
				slog.Warn("job tenant.expire disable failed", "tenantId", t.ID, "error", err)
				continue
			}
			disabled++
			a.Tenants.Invalidate(ctx, t.ID)
			if err := a.Session.RevokeTenant(ctx, t.ID, a.SSE); err != nil {
				slog.Warn("job tenant.expire revoke sessions failed", "tenantId", t.ID, "error", err)
			}
		}
		return fmt.Sprintf("tenantsDisabled=%d", disabled), nil
	})

	Register("tenant.expireRemind", "Send inbox expiry reminder to admins of tenants expiring within N days (default 7)", func(ctx context.Context, a *app.App, param string) (string, error) {
		if a == nil || !a.Features.Enabled("message") {
			return "message feature disabled, skipped", nil
		}
		days := 7
		if v, err := strconv.Atoi(strings.TrimSpace(param)); err == nil && v > 0 {
			days = v
		}
		now := time.Now().UTC()
		cutoff := now.Add(time.Duration(days) * 24 * time.Hour)
		var expiring []model.Tenant
		if err := db.From(ctx).
			Where("id <> ? AND status = ? AND expire_at IS NOT NULL AND expire_at > ? AND expire_at <= ?",
				a.Tenants.DefaultID(), model.StatusEnabled, now, cutoff).
			Find(&expiring).Error; err != nil {
			return "", err
		}
		msgSvc := message.NewService(a)
		notified := 0
		dayTag := now.Format("20060102")
		for _, t := range expiring {
			tctx := ctxkit.WithTenant(ctx, t.ID)
			var adminIDs []types.ID
			_ = db.From(tctx).Model(&model.User{}).
				Where("status = ? AND id IN (?)", model.StatusEnabled,
					db.From(tctx).Model(&model.UserRole{}).Select("user_id").
						Where("role_id IN (?)", db.From(tctx).Model(&model.Role{}).Select("id").Where("code = ? AND status = ?", model.RoleTenantAdmin, model.StatusEnabled)),
				).Pluck("id", &adminIDs).Error
			if len(adminIDs) == 0 {
				continue
			}
			dedupKey := "job:remind:tenant:" + t.ID.String() + ":" + dayTag
			if a.Cache != nil {
				ok, err := a.Cache.SetNX(ctx, dedupKey, "1", 25*time.Hour)
				if err != nil || !ok {
					continue
				}
			}
			expStr := t.ExpireAt.UTC().Format("2006-01-02 15:04 UTC")
			title := fmt.Sprintf("租户即将到期提醒 / Tenant Expiry Reminder (%s)", t.Name)
			content := fmt.Sprintf("租户「%s」将于 %s 到期，请及时联系平台管理员续期。\nTenant %q expires on %s. Please contact platform admin to renew.",
				t.Name, expStr, t.Name, expStr)
			cnt, err := msgSvc.SendInternal(tctx, 0, "System", adminIDs, "notice", title, content)
			if err != nil {
				if a.Cache != nil {
					_ = a.Cache.Del(ctx, dedupKey)
				}
				continue
			}
			notified += cnt
		}
		return fmt.Sprintf("expiringTenants=%d, messagesSent=%d", len(expiring), notified), nil
	})
}

// ---------------- DTO ----------------

type ListQuery struct {
	query.PageQuery
	Keyword string `form:"keyword"`
	Status  int16  `form:"status" binding:"omitempty,oneof=1 2"`
}

type LogQuery struct {
	query.PageQuery
	JobID  types.ID `form:"jobId"`
	Status int16    `form:"status" binding:"omitempty,oneof=1 2"`
}

type SaveRequest struct {
	Name     string `json:"name" binding:"required,max=64"`
	Handler  string `json:"handler" binding:"required,max=64"`
	CronExpr string `json:"cronExpr" binding:"required,max=64"`
	Param    string `json:"param" binding:"max=512"`
	Status   int16  `json:"status" binding:"required,oneof=1 2"`
	Remark   string `json:"remark" binding:"max=255"`
}

type StatusRequest struct {
	Status int16 `json:"status" binding:"required,oneof=1 2"`
}

type HandlerOptionDTO struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type JobDTO struct {
	ID        types.ID   `json:"id"`
	Name      string     `json:"name"`
	Handler   string     `json:"handler"`
	CronExpr  string     `json:"cronExpr"`
	Param     string     `json:"param"`
	Status    int16      `json:"status"`
	Remark    string     `json:"remark"`
	LastRunAt *time.Time `json:"lastRunAt"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type JobLogDTO struct {
	ID          types.ID   `json:"id"`
	JobID       types.ID   `json:"jobId"`
	JobName     string     `json:"jobName"`
	Handler     string     `json:"handler"`
	Param       string     `json:"param"`
	TriggerType string     `json:"triggerType"`
	Status      int16      `json:"status"`
	Message     string     `json:"message"`
	DurationMs  int        `json:"durationMs"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
}

// ---------------- Service ----------------

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) isPlatform(ctx context.Context) bool {
	return s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx))
}

func (s *Service) ListHandlers(ctx context.Context) ([]HandlerOptionDTO, error) {
	if !s.isPlatform(ctx) {
		return nil, errs.ErrForbidden
	}
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]HandlerOptionDTO, 0, len(registry))
	for _, h := range registry {
		out = append(out, HandlerOptionDTO{Name: h.Name, Description: h.Description})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *Service) List(ctx context.Context, q *ListQuery) ([]JobDTO, int64, error) {
	if !s.isPlatform(ctx) {
		return nil, 0, errs.ErrForbidden
	}
	tx := db.From(ctx).Model(&model.SysJob{}).
		Scopes(query.Like(q.Keyword, "name", "handler", "remark"), query.Eq("status", q.Status))
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SysJob
	if err := tx.Order("id ASC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]JobDTO, len(rows))
	for i := range rows {
		out[i] = toJobDTO(&rows[i])
	}
	return out, total, nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	if !s.isPlatform(ctx) {
		return 0, errs.ErrForbidden
	}
	if err := validateJobInput(req); err != nil {
		return 0, err
	}
	var dup int64
	if err := db.From(ctx).Model(&model.SysJob{}).Where("name = ?", strings.TrimSpace(req.Name)).Count(&dup).Error; err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, errs.Conflict("任务名称 %s 已存在", strings.TrimSpace(req.Name))
	}
	rec := &model.SysJob{
		Name:      strings.TrimSpace(req.Name),
		Handler:   strings.TrimSpace(req.Handler),
		CronExpr:  strings.TrimSpace(req.CronExpr),
		Param:     strings.TrimSpace(req.Param),
		Status:    req.Status,
		Remark:    strings.TrimSpace(req.Remark),
		CreatedBy: ctxkit.UserID(ctx),
	}
	if err := db.From(ctx).Create(rec).Error; err != nil {
		return 0, err
	}
	return rec.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	if !s.isPlatform(ctx) {
		return errs.ErrForbidden
	}
	if err := validateJobInput(req); err != nil {
		return err
	}
	var existing model.SysJob
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("定时任务")
		}
		return err
	}
	var dup int64
	if err := db.From(ctx).Model(&model.SysJob{}).Where("name = ? AND id <> ?", strings.TrimSpace(req.Name), id).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return errs.Conflict("任务名称 %s 已存在", strings.TrimSpace(req.Name))
	}
	return db.From(ctx).Model(&model.SysJob{}).Where("id = ?", id).Updates(map[string]any{
		"name":      strings.TrimSpace(req.Name),
		"handler":   strings.TrimSpace(req.Handler),
		"cron_expr": strings.TrimSpace(req.CronExpr),
		"param":     strings.TrimSpace(req.Param),
		"status":    req.Status,
		"remark":    strings.TrimSpace(req.Remark),
	}).Error
}

func (s *Service) UpdateStatus(ctx context.Context, id types.ID, status int16) error {
	if !s.isPlatform(ctx) {
		return errs.ErrForbidden
	}
	res := db.From(ctx).Model(&model.SysJob{}).Where("id = ?", id).Update("status", status)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("定时任务")
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	if !s.isPlatform(ctx) {
		return errs.ErrForbidden
	}
	res := db.From(ctx).Delete(&model.SysJob{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("定时任务")
	}
	return nil
}

func jobRunningKey(id types.ID) string {
	return "job:running:" + id.String()
}

func (s *Service) RunNow(ctx context.Context, id types.ID) (*JobLogDTO, error) {
	if !s.isPlatform(ctx) {
		return nil, errs.ErrForbidden
	}
	var j model.SysJob
	if err := db.From(ctx).First(&j, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("定时任务")
		}
		return nil, err
	}
	runKey := jobRunningKey(j.ID)
	acquired, err := s.app.Cache.SetNX(ctx, runKey, "1", defaultJobTimeout)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, errs.Biz("任务正在执行中，请稍后再试")
	}
	defer func() { _ = s.app.Cache.Del(context.Background(), runKey) }()

	jobCtx, cancel := context.WithTimeout(ctx, defaultJobTimeout)
	defer cancel()
	logRow := s.execute(jobCtx, &j, "manual")
	dto := toJobLogDTO(logRow)
	return &dto, nil
}

func (s *Service) ListLogs(ctx context.Context, q *LogQuery) ([]JobLogDTO, int64, error) {
	if !s.isPlatform(ctx) {
		return nil, 0, errs.ErrForbidden
	}
	tx := db.From(ctx).Model(&model.SysJobLog{}).
		Scopes(query.Eq("status", q.Status))
	if q.JobID != 0 {
		tx = tx.Where("job_id = ?", q.JobID)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SysJobLog
	if err := tx.Order("started_at DESC, id DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]JobLogDTO, len(rows))
	for i := range rows {
		out[i] = toJobLogDTO(&rows[i])
	}
	return out, total, nil
}

const defaultJobTimeout = 10 * time.Minute

func (s *Service) execute(ctx context.Context, j *model.SysJob, trigger string) *model.SysJobLog {
	start := time.Now().UTC()
	regMu.RLock()
	h, ok := registry[j.Handler]
	regMu.RUnlock()

	var (
		msg    string
		status = int16(model.StatusEnabled)
	)
	if !ok {
		status = model.StatusDisabled
		msg = "unregistered handler: " + j.Handler
	} else {
		func() {
			defer func() {
				if r := recover(); r != nil {
					status = model.StatusDisabled
					msg = fmt.Sprintf("panic: %v", r)
					slog.Error("job handler panicked", "jobId", j.ID, "handler", j.Handler, "panic", r, "stack", string(debug.Stack()))
				}
			}()
			out, err := h.Fn(ctx, s.app, j.Param)
			if err != nil {
				status = model.StatusDisabled
				msg = err.Error()
			} else {
				msg = out
			}
		}()
	}
	end := time.Now().UTC()
	logRow := &model.SysJobLog{
		JobID:       j.ID,
		JobName:     j.Name,
		Handler:     j.Handler,
		Param:       j.Param,
		TriggerType: trigger,
		Status:      status,
		Message:     &msg,
		DurationMs:  int(end.Sub(start).Milliseconds()),
		StartedAt:   start,
		FinishedAt:  &end,
	}
	// 日志写入独立于已取消的 job ctx，避免任务超时时丢失执行记录
	logCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = db.From(logCtx).Create(logRow).Error
	_ = db.From(logCtx).Model(&model.SysJob{}).Where("id = ?", j.ID).Update("last_run_at", start).Error
	return logRow
}

// StartScheduler 启动后台 Cron 调度循环（按分钟触发，带 Cache SetNX 分布式防重锁与停机等待函数）。
// 演示模式（app.demoMode=true）下自动跳过后台轮询，避免修改演示数据并确保免费云实例/Neon 闲置自动休眠。
func StartScheduler(ctx context.Context, a *app.App) func() {
	if a == nil || !a.Features.Enabled("job") {
		return func() {}
	}
	if a.Cfg != nil && a.Cfg.IsDemo() {
		slog.Info("job scheduler disabled in demo mode")
		return func() {}
	}
	svc := NewService(a)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				slog.Error("job scheduler loop panicked", "panic", r, "stack", string(debug.Stack()))
			}
		}()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				svc.tick(ctx, now.UTC(), &wg)
			}
		}
	}()
	return func() { wg.Wait() }
}

// Tick 扫描全部启用任务，命中当前分钟且获取分布式锁后异步执行。
func (s *Service) Tick(ctx context.Context, now time.Time) {
	s.tick(ctx, now, nil)
}

func (s *Service) tick(ctx context.Context, now time.Time, wg *sync.WaitGroup) {
	if !db.Ready() {
		return
	}
	var jobs []model.SysJob
	if err := db.From(ctx).Where("status = ?", model.StatusEnabled).Find(&jobs).Error; err != nil {
		slog.Warn("job scheduler list failed", "error", err)
		return
	}
	bucket := now.UTC().Format("200601021504")
	for i := range jobs {
		j := jobs[i]
		spec, err := cron.Parse(j.CronExpr)
		if err != nil || !spec.Matches(now) {
			continue
		}
		lockKey := fmt.Sprintf("job:lock:%s:%s", j.ID.String(), bucket)
		acquired, err := s.app.Cache.SetNX(ctx, lockKey, "1", 90*time.Second)
		if err != nil || !acquired {
			continue
		}
		runKey := jobRunningKey(j.ID)
		runAcquired, err := s.app.Cache.SetNX(ctx, runKey, "1", defaultJobTimeout)
		if err != nil || !runAcquired {
			continue
		}
		if wg != nil {
			wg.Add(1)
		}
		go func(job model.SysJob, rKey string) {
			if wg != nil {
				defer wg.Done()
			}
			defer func() { _ = s.app.Cache.Del(context.Background(), rKey) }()
			defer func() {
				if r := recover(); r != nil {
					slog.Error("job goroutine panicked", "jobId", job.ID, "handler", job.Handler, "panic", r, "stack", string(debug.Stack()))
				}
			}()
			jobCtx, cancel := context.WithTimeout(ctx, defaultJobTimeout)
			defer cancel()
			s.execute(jobCtx, &job, "cron")
		}(j, runKey)
	}
}

func validateJobInput(req *SaveRequest) error {
	regMu.RLock()
	_, ok := registry[strings.TrimSpace(req.Handler)]
	regMu.RUnlock()
	if !ok {
		return errs.Validation(errs.FieldError{Field: "handler", Message: "未注册的任务处理器"})
	}
	if _, err := cron.Parse(req.CronExpr); err != nil {
		return errs.Validation(errs.FieldError{Field: "cronExpr", Message: "Cron 表达式格式不正确"})
	}
	return nil
}

func toJobDTO(j *model.SysJob) JobDTO {
	return JobDTO{
		ID: j.ID, Name: j.Name, Handler: j.Handler, CronExpr: j.CronExpr, Param: j.Param,
		Status: j.Status, Remark: j.Remark, LastRunAt: j.LastRunAt, CreatedAt: j.CreatedAt, UpdatedAt: j.UpdatedAt,
	}
}

func toJobLogDTO(l *model.SysJobLog) JobLogDTO {
	msg := ""
	if l.Message != nil {
		msg = *l.Message
	}
	return JobLogDTO{
		ID: l.ID, JobID: l.JobID, JobName: l.JobName, Handler: l.Handler, Param: l.Param,
		TriggerType: l.TriggerType, Status: l.Status, Message: msg, DurationMs: l.DurationMs,
		StartedAt: l.StartedAt, FinishedAt: l.FinishedAt,
	}
}

// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) List(c *gin.Context) {
	q, ok := httpx.PageQuery[ListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.List(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) ListHandlers(c *gin.Context) {
	items, err := h.svc.ListHandlers(c.Request.Context())
	httpx.Data(c, items, err)
}

func (h *Handler) Create(c *gin.Context) {
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Update(c.Request.Context(), id, req))
}

func (h *Handler) UpdateStatus(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[StatusRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateStatus(c.Request.Context(), id, req.Status))
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Delete(c.Request.Context(), id))
}

func (h *Handler) RunNow(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	logRow, err := h.svc.RunNow(c.Request.Context(), id)
	httpx.Data(c, logRow, err)
}

func (h *Handler) ListLogs(c *gin.Context) {
	q, ok := httpx.PageQuery[LogQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.ListLogs(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}
