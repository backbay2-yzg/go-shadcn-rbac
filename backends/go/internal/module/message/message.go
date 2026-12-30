package message

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/sse"
)

type ListQuery struct {
	query.PageQuery
	Keyword    string `form:"keyword"`
	Category   string `form:"category" binding:"omitempty,oneof=system notice security"`
	UnreadOnly bool   `form:"unreadOnly"`
}

type SendRequest struct {
	UserIDs  []types.ID `json:"userIds" binding:"required,min=1,max=200"`
	Category string     `json:"category" binding:"omitempty,oneof=system notice security"`
	Title    string     `json:"title" binding:"required,max=200"`
	Content  string     `json:"content" binding:"required,max=10000"`
}

type MessageDTO struct {
	ID         types.ID   `json:"id"`
	UserID     types.ID   `json:"userId"`
	SenderID   types.ID   `json:"senderId"`
	SenderName string     `json:"senderName"`
	Category   string     `json:"category"`
	Title      string     `json:"title"`
	Content    string     `json:"content"`
	Read       bool       `json:"read"`
	ReadAt     *time.Time `json:"readAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type MessagePageDTO struct {
	Items       []MessageDTO `json:"items"`
	Total       int64        `json:"total"`
	Page        int          `json:"page"`
	PageSize    int          `json:"pageSize"`
	UnreadCount int64        `json:"unreadCount"`
}

type SendResultDTO struct {
	Count int `json:"count"`
}

type UnreadCountDTO struct {
	UnreadCount int64 `json:"unreadCount"`
}

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Service) UnreadCount(ctx context.Context) (*UnreadCountDTO, error) {
	uid := ctxkit.UserID(ctx)
	var unread int64
	if err := db.From(ctx).Model(&model.Message{}).
		Where("user_id = ? AND read_at IS NULL", uid).
		Count(&unread).Error; err != nil {
		return nil, err
	}
	return &UnreadCountDTO{UnreadCount: unread}, nil
}

func (s *Service) List(ctx context.Context, q *ListQuery) (*MessagePageDTO, error) {
	pq := q.PageQuery
	pq.Normalize()
	uid := ctxkit.UserID(ctx)
	base := db.From(ctx).Model(&model.Message{}).Where("user_id = ?", uid)
	var unread int64
	if err := db.From(ctx).Model(&model.Message{}).Where("user_id = ? AND read_at IS NULL", uid).Count(&unread).Error; err != nil {
		return nil, err
	}
	tx := base.Scopes(query.Like(q.Keyword, "title", "sender_name"))
	if q.Category != "" {
		tx = tx.Where("category = ?", q.Category)
	}
	if q.UnreadOnly {
		tx = tx.Where("read_at IS NULL")
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	var rows []model.Message
	if err := tx.Order("created_at DESC, id DESC").Scopes(query.Paginate(pq)).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]MessageDTO, len(rows))
	for i, r := range rows {
		items[i] = MessageDTO{
			ID:         r.ID,
			UserID:     r.UserID,
			SenderID:   r.SenderID,
			SenderName: r.SenderName,
			Category:   r.Category,
			Title:      r.Title,
			Content:    deref(r.Content),
			Read:       r.ReadAt != nil,
			ReadAt:     r.ReadAt,
			CreatedAt:  r.CreatedAt,
		}
	}
	return &MessagePageDTO{
		Items:       items,
		Total:       total,
		Page:        pq.Page,
		PageSize:    pq.PageSize,
		UnreadCount: unread,
	}, nil
}

// SendInternal 向当前租户内指定用户发送站内信并触发 SSE 实时推送（可供定时任务或业务模块复用）。
func (s *Service) SendInternal(ctx context.Context, senderID types.ID, senderName string, userIDs []types.ID, category, title, content string) (int, error) {
	ids := types.Unique(userIDs)
	if len(ids) == 0 {
		return 0, nil
	}
	if category == "" {
		category = "system"
	}
	var validIDs []types.ID
	if err := db.From(ctx).Model(&model.User{}).Where("id IN ?", ids).Pluck("id", &validIDs).Error; err != nil {
		return 0, err
	}
	if len(validIDs) == 0 {
		return 0, errs.Validation(errs.FieldError{Field: "userIds", Message: "接收用户不存在"})
	}
	title = strings.TrimSpace(title)
	rows := make([]model.Message, len(validIDs))
	for i, uid := range validIDs {
		c := content
		rows[i] = model.Message{
			UserID:     uid,
			SenderID:   senderID,
			SenderName: senderName,
			Category:   category,
			Title:      title,
			Content:    &c,
		}
	}
	if err := db.From(ctx).CreateInBatches(&rows, 200).Error; err != nil {
		return 0, err
	}
	tid := ctxkit.MustTenantID(ctx)
	if s.app != nil && s.app.SSE != nil {
		for _, r := range rows {
			s.app.SSE.PublishUser(tid, r.UserID, sse.Event{
				Type: "message",
				Payload: map[string]any{
					"id":         r.ID,
					"title":      r.Title,
					"category":   r.Category,
					"senderName": r.SenderName,
				},
			})
		}
	}
	return len(rows), nil
}

func (s *Service) Send(ctx context.Context, req *SendRequest) (*SendResultDTO, error) {
	id := ctxkit.IdentityFrom(ctx)
	cnt, err := s.SendInternal(ctx, id.UserID, id.Username, req.UserIDs, req.Category, req.Title, req.Content)
	if err != nil {
		return nil, err
	}
	return &SendResultDTO{Count: cnt}, nil
}

func (s *Service) MarkRead(ctx context.Context, id types.ID) error {
	uid := ctxkit.UserID(ctx)
	var m model.Message
	if err := db.From(ctx).Where("id = ? AND user_id = ?", id, uid).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("消息")
		}
		return err
	}
	if m.ReadAt != nil {
		return nil
	}
	now := time.Now().UTC()
	return db.From(ctx).Model(&model.Message{}).Where("id = ? AND user_id = ?", id, uid).Update("read_at", now).Error
}

func (s *Service) MarkAllRead(ctx context.Context) error {
	uid := ctxkit.UserID(ctx)
	now := time.Now().UTC()
	return db.From(ctx).Model(&model.Message{}).
		Where("user_id = ? AND read_at IS NULL", uid).
		Update("read_at", now).Error
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	uid := ctxkit.UserID(ctx)
	res := db.From(ctx).Where("id = ? AND user_id = ?", id, uid).Delete(&model.Message{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("消息")
	}
	return nil
}

// ---------------- Handler ----------------

type Handler struct {
	svc *Service
	app *app.App
}

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a), app: a} }

func (h *Handler) List(c *gin.Context) {
	q, ok := httpx.PageQuery[ListQuery](c)
	if !ok {
		return
	}
	out, err := h.svc.List(c.Request.Context(), q)
	httpx.Data(c, out, err)
}

func (h *Handler) UnreadCount(c *gin.Context) {
	out, err := h.svc.UnreadCount(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) Send(c *gin.Context) {
	req, ok := httpx.JSON[SendRequest](c)
	if !ok {
		return
	}
	out, err := h.svc.Send(c.Request.Context(), req)
	httpx.Data(c, out, err)
}

func (h *Handler) MarkRead(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.MarkRead(c.Request.Context(), id))
}

func (h *Handler) MarkAllRead(c *gin.Context) {
	httpx.Done(c, h.svc.MarkAllRead(c.Request.Context()))
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Delete(c.Request.Context(), id))
}

// Stream 实时 SSE 推送流（通过 Authorization: Bearer 头认证，避免 JWT 出现在 URL 查询参数中）。
func (h *Handler) Stream(c *gin.Context) {
	ctx := c.Request.Context()
	id := ctxkit.IdentityFrom(ctx)
	if id == nil || h.app == nil || h.app.SSE == nil {
		resp.Fail(c, errs.ErrUnauthorized)
		return
	}

	ch, unsub, err := h.app.SSE.SubscribeWithLimit(id.TenantID, id.UserID, id.SessionID)
	if err != nil {
		if errors.Is(err, sse.ErrTooManyConnections) {
			resp.Fail(c, errs.ErrTooManyRequests.WithMsg("实时消息连接数已达上限"))
			return
		}
		resp.Fail(c, errs.Biz("服务正在关闭"))
		return
	}
	defer unsub()

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	writeEvent := func(ev sse.Event) {
		b, err := json.Marshal(ev)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", ev.Type, b)
		if flusher != nil {
			flusher.Flush()
		}
	}

	writeEvent(sse.Event{Type: "connected", Timestamp: time.Now().UTC()})

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	hubDone := h.app.SSE.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case <-hubDone:
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			writeEvent(ev)
			if ev.Type == "kick" {
				return
			}
		case <-ticker.C:
			if h.app.Session != nil && h.app.Session.IsRevoked(ctx, id.SessionID) {
				writeEvent(sse.Event{Type: "kick", Payload: map[string]any{"sessionId": id.SessionID}})
				return
			}
			if h.app.Tenants != nil && h.app.Tenants.CheckActive(ctx, id.TenantID) != nil {
				return
			}
			_, _ = fmt.Fprint(c.Writer, ": ping\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}
