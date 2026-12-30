package notice

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
	"rbac/server/internal/service/sse"
)

// ---------------- DTO ----------------

type ListQuery struct {
	query.PageQuery
	Keyword    string `form:"keyword"`
	NoticeType string `form:"noticeType" binding:"omitempty,oneof=announcement notice"`
	Status     int16  `form:"status" binding:"omitempty,oneof=1 2"`
}

type PublishedQuery struct {
	query.PageQuery
}

type SaveRequest struct {
	Title         string     `json:"title" binding:"required,max=128"`
	NoticeType    string     `json:"noticeType" binding:"required,oneof=announcement notice"`
	Content       string     `json:"content" binding:"max=65536"`
	AttachmentIDs []types.ID `json:"attachmentIds" binding:"max=20"`
	Status        int16      `json:"status" binding:"required,oneof=1 2"`
}

type AttachmentDTO struct {
	ID           types.ID `json:"id"`
	OriginalName string   `json:"originalName"`
	Size         int64    `json:"size"`
	MimeType     string   `json:"mimeType"`
}

type NoticeDTO struct {
	ID            types.ID        `json:"id"`
	Title         string          `json:"title"`
	NoticeType    string          `json:"noticeType"`
	Content       string          `json:"content"`
	AttachmentIDs []types.ID      `json:"attachmentIds"`
	Attachments   []AttachmentDTO `json:"attachments"`
	Status        int16           `json:"status"`
	PublishedAt   *time.Time      `json:"publishedAt"`
	CreatedBy     types.ID        `json:"createdBy"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

type PublishedNoticeDTO struct {
	NoticeDTO
	Read bool `json:"read"`
}

type PublishedNoticePageDTO struct {
	Items       []PublishedNoticeDTO `json:"items"`
	Total       int64                `json:"total"`
	Page        int                  `json:"page"`
	PageSize    int                  `json:"pageSize"`
	UnreadCount int64                `json:"unreadCount"`
}

// ---------------- Service ----------------

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) List(ctx context.Context, q *ListQuery) ([]NoticeDTO, int64, error) {
	tx := db.From(ctx).Model(&model.Notice{}).
		Scopes(query.Like(q.Keyword, "title"), query.Eq("status", q.Status))
	if q.NoticeType != "" {
		tx = tx.Where("notice_type = ?", q.NoticeType)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Notice
	if err := tx.Order("created_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out, err := s.toDTOs(ctx, rows)
	return out, total, err
}

func (s *Service) Get(ctx context.Context, id types.ID) (*NoticeDTO, error) {
	var row model.Notice
	if err := db.From(ctx).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("公告")
		}
		return nil, err
	}
	dtos, err := s.toDTOs(ctx, []model.Notice{row})
	if err != nil {
		return nil, err
	}
	return &dtos[0], nil
}

func (s *Service) validateAttachments(ctx context.Context, ids []types.ID) ([]types.ID, error) {
	uniq := types.Unique(ids)
	if len(uniq) == 0 {
		return []types.ID{}, nil
	}
	var cnt int64
	if err := db.From(ctx).Model(&model.SysFile{}).
		Scopes(perm.DataScope(ctx, "sys_file.dept_id", "sys_file.created_by")).
		Where("sys_file.id IN ?", uniq).Count(&cnt).Error; err != nil {
		return nil, err
	}
	if int(cnt) != len(uniq) {
		return nil, errs.Validation(errs.FieldError{Field: "attachmentIds", Message: "包含不存在的附件"})
	}
	return uniq, nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	attIDs, err := s.validateAttachments(ctx, req.AttachmentIDs)
	if err != nil {
		return 0, err
	}
	content := req.Content
	attJSON := encodeIDs(attIDs)
	now := time.Now().UTC()
	var pubAt *time.Time
	if req.Status == model.StatusEnabled {
		pubAt = &now
	}
	rec := &model.Notice{
		Title:         strings.TrimSpace(req.Title),
		NoticeType:    req.NoticeType,
		Content:       &content,
		AttachmentIDs: &attJSON,
		Status:        req.Status,
		PublishedAt:   pubAt,
		CreatedBy:     ctxkit.UserID(ctx),
	}
	if err := db.From(ctx).Create(rec).Error; err != nil {
		return 0, err
	}
	if rec.Status == model.StatusEnabled && s.app != nil && s.app.SSE != nil {
		s.app.SSE.PublishTenant(ctxkit.MustTenantID(ctx), sse.Event{
			Type:    "notice",
			Payload: map[string]any{"id": rec.ID, "title": rec.Title, "noticeType": rec.NoticeType},
		})
	}
	return rec.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	var existing model.Notice
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("公告")
		}
		return err
	}
	attIDs, err := s.validateAttachments(ctx, req.AttachmentIDs)
	if err != nil {
		return err
	}
	attJSON := encodeIDs(attIDs)
	updates := map[string]any{
		"title":          strings.TrimSpace(req.Title),
		"notice_type":    req.NoticeType,
		"content":        req.Content,
		"attachment_ids": attJSON,
		"status":         req.Status,
	}
	if req.Status == model.StatusEnabled && existing.PublishedAt == nil {
		now := time.Now().UTC()
		updates["published_at"] = now
	}
	if err := db.From(ctx).Model(&model.Notice{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}
	if req.Status == model.StatusEnabled && existing.Status != model.StatusEnabled && s.app != nil && s.app.SSE != nil {
		s.app.SSE.PublishTenant(ctxkit.MustTenantID(ctx), sse.Event{
			Type:    "notice",
			Payload: map[string]any{"id": id, "title": strings.TrimSpace(req.Title), "noticeType": req.NoticeType},
		})
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	var existing model.Notice
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("公告")
		}
		return err
	}
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("notice_id = ?", id).Delete(&model.NoticeRead{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Notice{}, id).Error
	})
}

// ListPublished 当前用户可见的已发布公告列表及未读总数。
func (s *Service) ListPublished(ctx context.Context, q *PublishedQuery) (*PublishedNoticePageDTO, error) {
	pq := q.PageQuery
	pq.Normalize()
	uid := ctxkit.UserID(ctx)
	tx := db.From(ctx).Model(&model.Notice{}).Where("status = ?", model.StatusEnabled)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}
	var readCount int64
	if err := db.From(ctx).Model(&model.Notice{}).
		Where("status = ? AND id IN (?)", model.StatusEnabled,
			db.From(ctx).Model(&model.NoticeRead{}).Select("notice_id").Where("user_id = ?", uid)).
		Count(&readCount).Error; err != nil {
		return nil, err
	}
	unread := total - readCount
	if unread < 0 {
		unread = 0
	}

	var rows []model.Notice
	if err := tx.Order("published_at DESC, id DESC").Scopes(query.Paginate(pq)).Find(&rows).Error; err != nil {
		return nil, err
	}
	dtos, err := s.toDTOs(ctx, rows)
	if err != nil {
		return nil, err
	}
	readSet := map[types.ID]bool{}
	if len(rows) > 0 {
		ids := make([]types.ID, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		var readIDs []types.ID
		if err := db.From(ctx).Model(&model.NoticeRead{}).
			Where("user_id = ? AND notice_id IN ?", uid, ids).
			Pluck("notice_id", &readIDs).Error; err != nil {
			return nil, err
		}
		for _, rid := range readIDs {
			readSet[rid] = true
		}
	}
	items := make([]PublishedNoticeDTO, len(dtos))
	for i, d := range dtos {
		items[i] = PublishedNoticeDTO{NoticeDTO: d, Read: readSet[d.ID]}
	}
	return &PublishedNoticePageDTO{
		Items: items, Total: total, Page: pq.Page, PageSize: pq.PageSize, UnreadCount: unread,
	}, nil
}

// MarkRead 幂等标记已发布公告为已读。
func (s *Service) MarkRead(ctx context.Context, id types.ID) error {
	var n model.Notice
	if err := db.From(ctx).Select("id").Where("id = ? AND status = ?", id, model.StatusEnabled).First(&n).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("公告")
		}
		return err
	}
	rec := &model.NoticeRead{
		NoticeID: id,
		UserID:   ctxkit.UserID(ctx),
		ReadAt:   time.Now().UTC(),
	}
	return db.From(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(rec).Error
}

func (s *Service) toDTOs(ctx context.Context, rows []model.Notice) ([]NoticeDTO, error) {
	if len(rows) == 0 {
		return []NoticeDTO{}, nil
	}
	var allFileIDs []types.ID
	parsedIDs := make([][]types.ID, len(rows))
	for i, r := range rows {
		ids := decodeIDs(r.AttachmentIDs)
		parsedIDs[i] = ids
		allFileIDs = append(allFileIDs, ids...)
	}
	fileMap := map[types.ID]AttachmentDTO{}
	if len(allFileIDs) > 0 {
		var files []model.SysFile
		if err := db.From(ctx).Select("id", "original_name", "size", "mime_type").
			Where("id IN ?", types.Unique(allFileIDs)).Find(&files).Error; err != nil {
			return nil, err
		}
		for _, f := range files {
			fileMap[f.ID] = AttachmentDTO{ID: f.ID, OriginalName: f.OriginalName, Size: f.Size, MimeType: f.MimeType}
		}
	}
	out := make([]NoticeDTO, len(rows))
	for i, r := range rows {
		content := ""
		if r.Content != nil {
			content = *r.Content
		}
		ids := parsedIDs[i]
		if ids == nil {
			ids = []types.ID{}
		}
		atts := make([]AttachmentDTO, 0, len(ids))
		for _, fid := range ids {
			if a, ok := fileMap[fid]; ok {
				atts = append(atts, a)
			}
		}
		out[i] = NoticeDTO{
			ID: r.ID, Title: r.Title, NoticeType: r.NoticeType, Content: content,
			AttachmentIDs: ids, Attachments: atts, Status: r.Status,
			PublishedAt: r.PublishedAt, CreatedBy: r.CreatedBy,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
	}
	return out, nil
}

func encodeIDs(ids []types.ID) string {
	if len(ids) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(ids)
	return string(b)
}

func decodeIDs(raw *string) []types.ID {
	if raw == nil || *raw == "" {
		return []types.ID{}
	}
	var ids []types.ID
	if json.Unmarshal([]byte(*raw), &ids) != nil || ids == nil {
		return []types.ID{}
	}
	return ids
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

func (h *Handler) ListPublished(c *gin.Context) {
	q, ok := httpx.PageQuery[PublishedQuery](c)
	if !ok {
		return
	}
	res, err := h.svc.ListPublished(c.Request.Context(), q)
	httpx.Data(c, res, err)
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	dto, err := h.svc.Get(c.Request.Context(), id)
	httpx.Data(c, dto, err)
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

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Delete(c.Request.Context(), id))
}

func (h *Handler) MarkRead(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.MarkRead(c.Request.Context(), id))
}
