package file

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/resp"
)

const maxUploadBodyBytes = maxUploadSize + (1 << 20) // 20 MiB payload + multipart overhead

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

func (h *Handler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBodyBytes)
	fh, err := c.FormFile("file")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			resp.Fail(c, errs.Biz("文件大小超过限制"))
			return
		}
		resp.Fail(c, errs.Validation(errs.FieldError{Field: "file", Message: "不能为空"}))
		return
	}
	f, err := fh.Open()
	if err != nil {
		resp.Fail(c, err)
		return
	}
	defer f.Close()

	dto, err := h.svc.Upload(c.Request.Context(), fh.Filename, f, c.PostForm("bizType"))
	httpx.Data(c, dto, err)
}

func (h *Handler) DownloadURL(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	forceDownload := c.Query("download") == "true" || c.Query("download") == "1"
	dto, err := h.svc.GetDownloadURL(c.Request.Context(), id, forceDownload)
	httpx.Data(c, dto, err)
}

func (h *Handler) Download(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	f, redirectURL, rc, err := h.svc.OpenForDownload(c.Request.Context(), id)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	if redirectURL != "" {
		c.Redirect(http.StatusFound, redirectURL)
		return
	}
	defer rc.Close()
	writeFileStream(c, f.OriginalName, f.MimeType, f.Ext, f.Size, true, rc)
}

func (h *Handler) DownloadByTicket(c *gin.Context) {
	token := c.Param("token")
	f, rc, forceAttach, err := h.svc.OpenByTicket(c.Request.Context(), token)
	if err != nil {
		resp.Fail(c, err)
		return
	}
	defer rc.Close()
	writeFileStream(c, f.OriginalName, f.MimeType, f.Ext, f.Size, forceAttach, rc)
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Delete(c.Request.Context(), id))
}

func (h *Handler) ListStorages(c *gin.Context) {
	items, err := h.svc.ListStorages(c.Request.Context())
	httpx.Data(c, items, err)
}

func (h *Handler) CreateStorage(c *gin.Context) {
	req, ok := httpx.JSON[StorageConfigSaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.CreateStorage(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) UpdateStorage(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[StorageConfigSaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.UpdateStorage(c.Request.Context(), id, req))
}

func (h *Handler) DeleteStorage(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.DeleteStorage(c.Request.Context(), id))
}

func writeFileStream(c *gin.Context, filename, mimeType, ext string, size int64, forceAttachment bool, rc io.Reader) {
	c.Header("X-Content-Type-Options", "nosniff")
	if IsDangerousInline(ext, mimeType) {
		forceAttachment = true
		c.Header("Content-Security-Policy", "sandbox")
	}
	disposition := "inline"
	if forceAttachment {
		disposition = "attachment"
	}
	c.Header("Content-Disposition", fmt.Sprintf(`%s; filename*=UTF-8''%s`, disposition, url.PathEscape(filename)))
	if size > 0 {
		c.Header("Content-Length", strconv.FormatInt(size, 10))
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	c.Status(http.StatusOK)
	c.Header("Content-Type", mimeType)
	_, _ = io.Copy(c.Writer, rc)
}
