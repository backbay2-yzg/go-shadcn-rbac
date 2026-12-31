package file

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/netguard"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/storage"
	"rbac/server/internal/pkg/strx"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
)

const (
	maxUploadSize = 20 << 20 // 20 MiB
	ticketTTL     = 5 * time.Minute
)

var allowedExts = map[string]bool{
	"jpg": true, "jpeg": true, "png": true, "gif": true, "webp": true, "svg": true,
	"pdf": true, "doc": true, "docx": true, "xls": true, "xlsx": true, "ppt": true, "pptx": true,
	"txt": true, "md": true, "csv": true, "zip": true, "json": true,
}

var rasterImageExts = map[string]bool{
	"jpg": true, "jpeg": true, "png": true, "gif": true, "webp": true,
}

var blockedMimePrefixes = []string{
	"text/html",
	"application/x-msdownload",
	"application/x-dosexec",
	"application/x-executable",
	"application/x-elf",
	"application/x-mach-binary",
	"application/x-sh",
}

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func scoped(ctx context.Context) *gorm.DB {
	return db.From(ctx).Model(&model.SysFile{}).Scopes(perm.DataScope(ctx, "sys_file.dept_id", "sys_file.created_by"))
}

// List 文件分页列表（受数据权限过滤）。
func (s *Service) List(ctx context.Context, q *ListQuery) ([]FileDTO, int64, error) {
	tx := scoped(ctx).
		Scopes(query.Like(q.Keyword, "sys_file.original_name", "sys_file.object_key"))
	if strings.TrimSpace(q.BizType) != "" {
		tx = tx.Where("sys_file.biz_type = ?", strings.TrimSpace(q.BizType))
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SysFile
	if err := tx.Order("sys_file.created_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]FileDTO, len(rows))
	for i, r := range rows {
		out[i] = toFileDTO(&r)
	}
	return out, total, nil
}

// Upload 流式写入临时文件并校验扩展名/大小/MIME 后写入默认存储并记录 sys_file。
func (s *Service) Upload(ctx context.Context, originalName string, r io.Reader, bizType string) (*FileDTO, error) {
	originalName = strings.TrimSpace(filepath.Base(originalName))
	if originalName == "" || originalName == "." || originalName == "/" {
		return nil, errs.Biz("文件名无效")
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(originalName), "."))
	if !allowedExts[ext] {
		return nil, errs.Biz("不支持的文件类型")
	}
	bizType = strx.TruncateUTF8(strings.TrimSpace(bizType), 64)
	if bizType == "" {
		bizType = "general"
	}
	if bizType == "avatar" && !rasterImageExts[ext] {
		return nil, errs.Biz("仅支持 JPG/PNG/GIF/WebP 格式的头像图片")
	}

	tmp, err := os.CreateTemp("", "rbac-upload-*")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	hasher := sha256.New()
	var sniffBuf bytes.Buffer
	mw := io.MultiWriter(tmp, hasher)
	limited := io.LimitReader(r, maxUploadSize+1)
	n1, err := io.CopyN(io.MultiWriter(mw, &sniffBuf), limited, 512)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	n2, err := io.Copy(mw, limited)
	if err != nil {
		return nil, err
	}
	totalSize := n1 + n2
	if totalSize == 0 {
		return nil, errs.Biz("文件内容不能为空")
	}
	if totalSize > maxUploadSize {
		return nil, errs.Biz("文件大小超过限制")
	}

	sniffed := http.DetectContentType(sniffBuf.Bytes())
	mimeType, err := validateMime(ext, sniffed)
	if err != nil {
		return nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	sc, cfg, drv, err := s.defaultDriver(ctx)
	if err != nil {
		return nil, err
	}
	tid := ctxkit.MustTenantID(ctx)
	id := idgen.Next()
	now := time.Now().UTC()
	key := fmt.Sprintf("t/%s/%s/%s.%s", tid.String(), now.Format("2006/01"), id.String(), ext)
	if sc.Driver == storage.DriverS3 {
		if prefix, pErr := storage.NormalizeKeyPrefix(cfg.KeyPrefix); pErr == nil && prefix != "" {
			key = prefix + "/" + key
		}
	}

	if err := drv.Put(ctx, key, tmp, totalSize, mimeType); err != nil {
		return nil, err
	}

	var deptID types.ID
	if snap := perm.SnapshotFrom(ctx); snap != nil {
		deptID = snap.DeptID
	}

	rec := &model.SysFile{
		Base:         model.Base{ID: id, CreatedAt: now, UpdatedAt: now},
		StorageID:    sc.ID,
		Driver:       sc.Driver,
		ObjectKey:    key,
		OriginalName: strx.TruncateUTF8(originalName, 255),
		Ext:          ext,
		MimeType:     mimeType,
		Size:         totalSize,
		SHA256:       hex.EncodeToString(hasher.Sum(nil)),
		BizType:      bizType,
		DeptID:       deptID,
		CreatedBy:    ctxkit.UserID(ctx),
	}
	if err := db.From(ctx).Create(rec).Error; err != nil {
		_ = drv.Delete(ctx, key)
		return nil, err
	}
	dto := toFileDTO(rec)
	return &dto, nil
}

// ResolveAvatarURL 解析 file:<id> 头像短链（仅校验 bizType == "avatar" 才签发短时下载链接，防止私有文件泄露）。
func (s *Service) ResolveAvatarURL(ctx context.Context, raw string) string {
	idStr, ok := strings.CutPrefix(raw, "file:")
	if !ok || idStr == "" {
		return raw
	}
	fid, err := types.ParseID(idStr)
	if err != nil {
		return ""
	}
	var f model.SysFile
	if err := db.From(ctx).Select("id", "biz_type").First(&f, fid).Error; err != nil || f.BizType != "avatar" {
		return ""
	}
	u, err := s.GetDownloadURL(ctx, fid, false)
	if err != nil {
		return ""
	}
	return u.URL
}

type ticketPayload struct {
	TenantID        types.ID `json:"tenantId"`
	FileID          types.ID `json:"fileId"`
	ForceAttachment bool     `json:"forceAttachment"`
}

// GetDownloadURL 生成短时访问链接（S3 预签名或本地短时票据）。
func (s *Service) GetDownloadURL(ctx context.Context, id types.ID, forceDownload bool) (*DownloadURLDTO, error) {
	f, err := s.loadForRead(ctx, id)
	if err != nil {
		return nil, err
	}
	forceAttach := forceDownload || IsDangerousInline(f.Ext, f.MimeType)
	drv, err := s.driverByID(ctx, f.StorageID)
	if err != nil {
		return nil, err
	}
	if presigned, err := drv.PresignGet(ctx, f.ObjectKey, ticketTTL, f.OriginalName, forceAttach); err != nil {
		return nil, err
	} else if presigned != "" {
		return &DownloadURLDTO{URL: presigned, ExpiresIn: int(ticketTTL.Seconds())}, nil
	}

	token, err := security.RandomToken(24)
	if err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(ticketPayload{
		TenantID:        ctxkit.MustTenantID(ctx),
		FileID:          f.ID,
		ForceAttachment: forceAttach,
	})
	if err := s.app.Cache.Set(ctx, ticketKey(token), string(payload), ticketTTL); err != nil {
		return nil, err
	}
	return &DownloadURLDTO{
		URL:       "/api/v1/public/files/ticket/" + token,
		ExpiresIn: int(ticketTTL.Seconds()),
	}, nil
}

// OpenForDownload 鉴权下载：S3 返回预签名 URL，本地返回文件流。
func (s *Service) OpenForDownload(ctx context.Context, id types.ID) (f *model.SysFile, redirectURL string, rc io.ReadCloser, err error) {
	f, err = s.loadScoped(ctx, id)
	if err != nil {
		return nil, "", nil, err
	}
	drv, err := s.driverByID(ctx, f.StorageID)
	if err != nil {
		return nil, "", nil, err
	}
	if u, err := drv.PresignGet(ctx, f.ObjectKey, ticketTTL, f.OriginalName, true); err != nil {
		return nil, "", nil, err
	} else if u != "" {
		return f, u, nil, nil
	}
	rc, err = drv.Get(ctx, f.ObjectKey)
	if err != nil {
		return nil, "", nil, errs.NotFound("文件")
	}
	return f, "", rc, nil
}

// OpenByTicket 凭短时票据打开本地文件流。
func (s *Service) OpenByTicket(ctx context.Context, token string) (*model.SysFile, io.ReadCloser, bool, error) {
	raw, ok, err := s.app.Cache.Get(ctx, ticketKey(token))
	if err != nil || !ok {
		return nil, nil, false, errs.NotFound("文件")
	}
	var p ticketPayload
	if json.Unmarshal([]byte(raw), &p) != nil {
		return nil, nil, false, errs.NotFound("文件")
	}
	tctx := ctxkit.WithTenant(ctx, p.TenantID)
	if err := s.app.Tenants.CheckActive(tctx, p.TenantID); err != nil {
		return nil, nil, false, errs.NotFound("文件")
	}
	var f model.SysFile
	if err := db.From(tctx).First(&f, p.FileID).Error; err != nil {
		return nil, nil, false, errs.NotFound("文件")
	}
	drv, err := s.driverByID(tctx, f.StorageID)
	if err != nil {
		return nil, nil, false, err
	}
	rc, err := drv.Get(tctx, f.ObjectKey)
	if err != nil {
		return nil, nil, false, errs.NotFound("文件")
	}
	return &f, rc, p.ForceAttachment || IsDangerousInline(f.Ext, f.MimeType), nil
}

// Delete 删除文件记录并尝试清理底层存储对象。
func (s *Service) Delete(ctx context.Context, id types.ID) error {
	f, err := s.loadScoped(ctx, id)
	if err != nil {
		return err
	}
	if err := db.From(ctx).Delete(&model.SysFile{}, f.ID).Error; err != nil {
		return err
	}
	if drv, err := s.driverByID(ctx, f.StorageID); err == nil {
		_ = drv.Delete(ctx, f.ObjectKey)
	}
	return nil
}

// ---------------- 存储配置管理（租户化 + 平台兜底，普通租户仅限 S3） ----------------

func (s *Service) platformCtx(ctx context.Context) context.Context {
	return ctxkit.WithTenant(ctx, s.app.Tenants.DefaultID())
}

func (s *Service) ListStorages(ctx context.Context) ([]StorageConfigDTO, error) {
	var rows []model.StorageConfig
	if err := db.From(ctx).Order("is_default DESC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]StorageConfigDTO, 0, len(rows)+1)
	hasActiveDefault := false
	for i := range rows {
		if rows[i].IsDefault && rows[i].Status == model.StatusEnabled {
			hasActiveDefault = true
		}
		cfg, _ := s.decryptConfig(&rows[i])
		out = append(out, toStorageDTO(&rows[i], cfg))
	}
	if !s.isPlatform(ctx) && !hasActiveDefault {
		if psc, err := s.findPlatformDefaultStorage(ctx); err == nil && psc != nil {
			out = append([]StorageConfigDTO{toInheritedStorageDTO(psc)}, out...)
		}
	}
	return out, nil
}

func (s *Service) CreateStorage(ctx context.Context, req *StorageConfigSaveRequest) (types.ID, error) {
	isPlat := s.isPlatform(ctx)
	if !isPlat && req.Driver != storage.DriverS3 {
		return 0, errs.Validation(errs.FieldError{Field: "driver", Message: "普通租户仅支持配置 S3 兼容对象存储"})
	}
	name := strings.TrimSpace(req.Name)
	var dup int64
	if err := db.From(ctx).Model(&model.StorageConfig{}).Where("name = ?", name).Count(&dup).Error; err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, errs.Conflict("存储名称 %s 已存在", name)
	}
	if req.IsDefault && req.Status != model.StatusEnabled {
		return 0, errs.Biz("默认存储配置不能停用")
	}
	cfg, err := buildStorageConfig(req, "")
	if err != nil {
		return 0, err
	}
	if err := s.validateStorageConfig(req.Driver, cfg); err != nil {
		return 0, err
	}
	enc, err := s.encryptConfig(cfg)
	if err != nil {
		return 0, err
	}
	rec := &model.StorageConfig{
		Name:       name,
		Driver:     req.Driver,
		IsDefault:  req.IsDefault,
		ConfigJSON: &enc,
		Status:     req.Status,
		Remark:     req.Remark,
	}
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		if req.IsDefault {
			if err := tx.Model(&model.StorageConfig{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(rec).Error
	})
	return rec.ID, err
}

func (s *Service) UpdateStorage(ctx context.Context, id types.ID, req *StorageConfigSaveRequest) error {
	isPlat := s.isPlatform(ctx)
	if !isPlat && req.Driver != storage.DriverS3 {
		return errs.Validation(errs.FieldError{Field: "driver", Message: "普通租户仅支持配置 S3 兼容对象存储"})
	}
	var existing model.StorageConfig
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("存储配置")
		}
		return err
	}
	name := strings.TrimSpace(req.Name)
	var dup int64
	if err := db.From(ctx).Model(&model.StorageConfig{}).Where("name = ? AND id <> ?", name, id).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return errs.Conflict("存储名称 %s 已存在", name)
	}
	oldCfg, _ := s.decryptConfig(&existing)
	cfg, err := buildStorageConfig(req, oldCfg.SecretAccessKey)
	if err != nil {
		return err
	}
	if err := s.validateStorageConfig(req.Driver, cfg); err != nil {
		return err
	}
	refCtx := ctx
	if isPlat {
		refCtx = ctxkit.SkipTenant(ctx)
	}
	var used int64
	if err := db.From(refCtx).Model(&model.SysFile{}).Where("storage_id = ?", id).Count(&used).Error; err != nil {
		return err
	}
	if used > 0 {
		oldBasePath := strings.TrimSpace(oldCfg.BasePath)
		if existing.Driver == storage.DriverLocal && oldBasePath == "" {
			oldBasePath = "./uploads"
		}
		if req.Driver != existing.Driver ||
			cfg.BasePath != oldBasePath ||
			cfg.Endpoint != strings.TrimSpace(oldCfg.Endpoint) ||
			cfg.Bucket != strings.TrimSpace(oldCfg.Bucket) {
			return errs.Biz("存储配置下存在关联文件，不能修改驱动或存储路径")
		}
	}
	// 平台租户必须保留至少一个默认存储；普通租户允许取消默认以回退平台默认存储（同时保留旧存储用于历史文件下载）
	if isPlat && existing.IsDefault && !req.IsDefault {
		return errs.Biz("至少保留一个默认存储配置")
	}
	if req.IsDefault && req.Status != model.StatusEnabled {
		return errs.Biz("默认存储配置不能停用")
	}
	enc, err := s.encryptConfig(cfg)
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(tx *gorm.DB) error {
		if req.IsDefault {
			if err := tx.Model(&model.StorageConfig{}).Where("is_default = ? AND id <> ?", true, id).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Model(&model.StorageConfig{}).Where("id = ?", id).Updates(map[string]any{
			"name":        name,
			"driver":      req.Driver,
			"is_default":  req.IsDefault,
			"config_json": enc,
			"status":      req.Status,
			"remark":      req.Remark,
		}).Error
	})
}

func (s *Service) DeleteStorage(ctx context.Context, id types.ID) error {
	isPlat := s.isPlatform(ctx)
	var existing model.StorageConfig
	if err := db.From(ctx).First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("存储配置")
		}
		return err
	}
	if existing.IsDefault && isPlat {
		return errs.Biz("默认存储配置不能删除")
	}
	// 平台租户删除前跨租户检查引用；普通租户检查本租户文件引用（无引用时允许直接删除自有默认存储以回退平台）
	refCtx := ctx
	if isPlat {
		refCtx = ctxkit.SkipTenant(ctx)
	}
	var used int64
	if err := db.From(refCtx).Model(&model.SysFile{}).Where("storage_id = ?", id).Count(&used).Error; err != nil {
		return err
	}
	if used > 0 {
		return errs.Biz("存储配置下仍有 %d 个文件引用，不能删除", used)
	}
	return db.From(ctx).Delete(&model.StorageConfig{}, id).Error
}

// ---------------- helpers ----------------

func (s *Service) isPlatform(ctx context.Context) bool {
	return s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx))
}

func (s *Service) loadScoped(ctx context.Context, id types.ID) (*model.SysFile, error) {
	var f model.SysFile
	if err := scoped(ctx).Where("sys_file.id = ?", id).First(&f).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("文件")
		}
		return nil, err
	}
	return &f, nil
}

// loadForRead 统一文件访问边界：仅允许（1）头像、（2）上传者本人、（3）具 files:file:download 权限且在数据范围内、
// （4）已被本租户已发布公告精确引用的附件；其余情况统一返回 40400 消除文件存在性侧信道。
func (s *Service) loadForRead(ctx context.Context, id types.ID) (*model.SysFile, error) {
	var f model.SysFile
	if err := db.From(ctx).First(&f, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("文件")
		}
		return nil, err
	}
	if f.BizType == "avatar" {
		return &f, nil
	}
	if f.CreatedBy != 0 && f.CreatedBy == ctxkit.UserID(ctx) {
		return &f, nil
	}
	snap := perm.SnapshotFrom(ctx)
	if snap == nil || snap.SuperAdmin || snap.Has("files:file:download") {
		if scopedFile, err := s.loadScoped(ctx, id); err == nil {
			return scopedFile, nil
		} else if !errors.Is(err, errs.ErrNotFound) {
			return nil, err
		}
	}
	referenced, err := s.isReferencedByPublishedNotice(ctx, id)
	if err != nil {
		return nil, err
	}
	if referenced {
		return &f, nil
	}
	return nil, errs.NotFound("文件")
}

func (s *Service) isReferencedByPublishedNotice(ctx context.Context, fileID types.ID) (bool, error) {
	if s.app != nil && s.app.Features != nil && !s.app.Features.Enabled("notice") {
		return false, nil
	}
	pattern := `%"` + fileID.String() + `"%`
	var notices []model.Notice
	if err := db.From(ctx).Select("id", "attachment_ids").
		Where("status = ? AND attachment_ids LIKE ?", model.StatusEnabled, pattern).
		Find(&notices).Error; err != nil {
		return false, err
	}
	for _, n := range notices {
		if n.AttachmentIDs == nil || *n.AttachmentIDs == "" {
			continue
		}
		var ids []types.ID
		if json.Unmarshal([]byte(*n.AttachmentIDs), &ids) != nil {
			continue
		}
		for _, aid := range ids {
			if aid == fileID {
				return true, nil
			}
		}
	}
	return false, nil
}

func (s *Service) findPlatformDefaultStorage(ctx context.Context) (*model.StorageConfig, error) {
	pctx := s.platformCtx(ctx)
	var sc model.StorageConfig
	err := db.From(pctx).Where("is_default = ? AND status = ?", true, model.StatusEnabled).First(&sc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = db.From(pctx).Where("status = ?", model.StatusEnabled).Order("id ASC").First(&sc).Error
	}
	if err != nil {
		return nil, err
	}
	return &sc, nil
}

func (s *Service) defaultDriver(ctx context.Context) (*model.StorageConfig, storage.Config, storage.Driver, error) {
	var sc *model.StorageConfig
	if s.isPlatform(ctx) {
		var err error
		sc, err = s.findPlatformDefaultStorage(ctx)
		if err != nil {
			return nil, storage.Config{}, nil, errs.Biz("未找到可用的默认存储配置")
		}
	} else {
		var own model.StorageConfig
		err := db.From(ctx).Where("is_default = ? AND status = ?", true, model.StatusEnabled).First(&own).Error
		switch {
		case err == nil:
			sc = &own
		case errors.Is(err, gorm.ErrRecordNotFound):
			sc, err = s.findPlatformDefaultStorage(ctx)
			if err != nil {
				return nil, storage.Config{}, nil, errs.Biz("未找到可用的默认存储配置")
			}
		default:
			return nil, storage.Config{}, nil, err
		}
	}
	cfg, drv, err := s.buildDriverWithConfig(sc)
	if err != nil {
		return nil, storage.Config{}, nil, err
	}
	return sc, cfg, drv, nil
}

// driverByID 按「当前租户 -> 平台租户 1」双源解析存储驱动，既兼容租户切换自有存储前的历史平台文件，又禁止跨租户访问其他租户的存储配置。
func (s *Service) driverByID(ctx context.Context, storageID types.ID) (storage.Driver, error) {
	var sc model.StorageConfig
	err := db.From(ctx).First(&sc, storageID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && !s.isPlatform(ctx) {
		err = db.From(s.platformCtx(ctx)).First(&sc, storageID).Error
	}
	if err != nil {
		return nil, errs.NotFound("存储配置")
	}
	_, drv, err := s.buildDriverWithConfig(&sc)
	return drv, err
}

func (s *Service) buildDriverWithConfig(sc *model.StorageConfig) (storage.Config, storage.Driver, error) {
	cfg, err := s.decryptConfig(sc)
	if err != nil {
		return storage.Config{}, nil, err
	}
	cfg.AllowPrivateOutbound = s.app.Cfg.Security.AllowPrivateOutbound
	cfg.AllowedRoot = s.app.Cfg.Storage.LocalAllowedRoot
	if sc.Driver == storage.DriverLocal && s.app.Cfg.Storage.LocalDir != "" && (cfg.BasePath == "" || cfg.BasePath == "./uploads") {
		cfg.BasePath = s.app.Cfg.Storage.LocalDir
	}
	drv, err := storage.New(sc.Driver, cfg)
	return cfg, drv, err
}

func (s *Service) encryptConfig(cfg storage.Config) (string, error) {
	return security.EncryptJSON(s.app.Cfg.EffectiveEncryptionKey(), cfg)
}

func (s *Service) decryptConfig(sc *model.StorageConfig) (storage.Config, error) {
	if sc.ConfigJSON == nil || *sc.ConfigJSON == "" {
		return storage.Config{}, nil
	}
	return security.DecryptJSON[storage.Config](s.app.Cfg.EffectiveEncryptionKey(), *sc.ConfigJSON)
}

func buildStorageConfig(req *StorageConfigSaveRequest, existingSecret string) (storage.Config, error) {
	if req.Driver == storage.DriverLocal {
		bp := strings.TrimSpace(req.BasePath)
		if bp == "" {
			bp = "./uploads"
		}
		return storage.Config{BasePath: bp}, nil
	}
	keyPrefix, err := storage.NormalizeKeyPrefix(req.KeyPrefix)
	if err != nil {
		return storage.Config{}, errs.Validation(errs.FieldError{Field: "keyPrefix", Message: "目录前缀格式不正确（仅允许字母/数字/._- 分段，不可含 .. 或反斜杠）"})
	}
	secret := strings.TrimSpace(req.SecretAccessKey)
	if secret == "" {
		secret = existingSecret
	}
	return storage.Config{
		Endpoint:        strings.TrimSpace(req.Endpoint),
		Region:          strings.TrimSpace(req.Region),
		Bucket:          strings.TrimSpace(req.Bucket),
		KeyPrefix:       keyPrefix,
		AccessKeyID:     strings.TrimSpace(req.AccessKeyID),
		SecretAccessKey: secret,
		ForcePathStyle:  req.ForcePathStyle,
	}, nil
}

func (s *Service) validateStorageConfig(driver string, cfg storage.Config) error {
	if driver == storage.DriverLocal {
		if _, err := storage.NewLocalWithRoot(cfg.BasePath, s.app.Cfg.Storage.LocalAllowedRoot); err != nil {
			return errs.Validation(errs.FieldError{Field: "basePath", Message: err.Error()})
		}
		return nil
	}
	if driver == storage.DriverS3 {
		var fe []errs.FieldError
		if cfg.Endpoint == "" {
			fe = append(fe, errs.FieldError{Field: "endpoint", Message: "不能为空"})
		} else if _, err := netguard.ValidateURL(cfg.Endpoint, s.app.Cfg.Security.AllowPrivateOutbound); err != nil {
			fe = append(fe, errs.FieldError{Field: "endpoint", Message: err.Error()})
		}
		if cfg.Bucket == "" {
			fe = append(fe, errs.FieldError{Field: "bucket", Message: "不能为空"})
		} else if err := netguard.ValidateS3Bucket(cfg.Bucket); err != nil {
			fe = append(fe, errs.FieldError{Field: "bucket", Message: err.Error()})
		}
		if cfg.AccessKeyID == "" {
			fe = append(fe, errs.FieldError{Field: "accessKeyId", Message: "不能为空"})
		}
		if cfg.SecretAccessKey == "" {
			fe = append(fe, errs.FieldError{Field: "secretAccessKey", Message: "不能为空"})
		}
		if len(fe) > 0 {
			return errs.Validation(fe...)
		}
	}
	return nil
}

func validateMime(ext, sniffed string) (string, error) {
	lower := strings.ToLower(sniffed)
	for _, blocked := range blockedMimePrefixes {
		if strings.HasPrefix(lower, blocked) {
			return "", errs.Biz("文件内容与扩展名不匹配或存在安全风险")
		}
	}
	if rasterImageExts[ext] && !strings.HasPrefix(lower, "image/") {
		return "", errs.Biz("文件内容与扩展名不匹配或存在安全风险")
	}
	switch ext {
	case "svg":
		return "image/svg+xml", nil
	case "json":
		return "application/json", nil
	case "csv":
		return "text/csv", nil
	case "md":
		return "text/markdown", nil
	case "pdf":
		if !strings.HasPrefix(lower, "application/pdf") {
			return "", errs.Biz("文件内容与扩展名不匹配或存在安全风险")
		}
		return "application/pdf", nil
	default:
		if semi := strings.IndexByte(sniffed, ';'); semi > 0 {
			return strings.TrimSpace(sniffed[:semi]), nil
		}
		return sniffed, nil
	}
}

// IsDangerousInline SVG/HTML/XML 禁止内联渲染，必须强制附件下载。
func IsDangerousInline(ext, mimeType string) bool {
	switch strings.ToLower(ext) {
	case "svg", "html", "htm", "xhtml", "xml":
		return true
	}
	lower := strings.ToLower(mimeType)
	return strings.Contains(lower, "svg") || strings.Contains(lower, "html") || strings.Contains(lower, "xml")
}

func ticketKey(token string) string { return "file:ticket:" + security.SHA256Hex(token) }

func toFileDTO(f *model.SysFile) FileDTO {
	return FileDTO{
		ID: f.ID, StorageID: f.StorageID, Driver: f.Driver, ObjectKey: f.ObjectKey,
		OriginalName: f.OriginalName, Ext: f.Ext, MimeType: f.MimeType, Size: f.Size,
		SHA256: f.SHA256, BizType: f.BizType, CreatedBy: f.CreatedBy, CreatedAt: f.CreatedAt,
	}
}

func toStorageDTO(sc *model.StorageConfig, cfg storage.Config) StorageConfigDTO {
	return StorageConfigDTO{
		ID: sc.ID, Name: sc.Name, Driver: sc.Driver, IsDefault: sc.IsDefault, Inherited: false,
		BasePath: cfg.BasePath, Endpoint: cfg.Endpoint, Region: cfg.Region,
		Bucket: cfg.Bucket, KeyPrefix: cfg.KeyPrefix, AccessKeyID: cfg.AccessKeyID,
		HasSecret: cfg.SecretAccessKey != "", ForcePathStyle: cfg.ForcePathStyle,
		Status: sc.Status, Remark: sc.Remark, UpdatedAt: sc.UpdatedAt,
	}
}

// toInheritedStorageDTO 将平台兜底存储脱敏后展示给普通租户（绝不泄露平台目录、桶、端点与访问密钥）。
func toInheritedStorageDTO(sc *model.StorageConfig) StorageConfigDTO {
	return StorageConfigDTO{
		ID: sc.ID, Name: sc.Name, Driver: sc.Driver, IsDefault: true, Inherited: true,
		HasSecret: false, Status: sc.Status, Remark: sc.Remark, UpdatedAt: sc.UpdatedAt,
	}
}
