package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	DriverLocal = "local"
	DriverS3    = "s3"
)

var keyPrefixSegRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// NormalizeKeyPrefix 规范化并校验可选 S3 目录前缀（如 "saas/uploads"）；空串合法，禁止路径穿越与反斜杠。
func NormalizeKeyPrefix(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.ContainsAny(s, "\\\r\n\x00") {
		return "", errors.New("keyPrefix contains invalid characters")
	}
	s = strings.Trim(s, "/")
	if s == "" {
		return "", nil
	}
	if len(s) > 128 {
		return "", errors.New("keyPrefix exceeds 128 characters")
	}
	segs := strings.Split(s, "/")
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." || !keyPrefixSegRe.MatchString(seg) {
			return "", fmt.Errorf("invalid keyPrefix segment %q", seg)
		}
	}
	return strings.Join(segs, "/"), nil
}

// Config 存储驱动配置（序列化为 JSON 并加密存库）。
type Config struct {
	BasePath             string `json:"basePath,omitempty"`
	Endpoint             string `json:"endpoint,omitempty"`
	Region               string `json:"region,omitempty"`
	Bucket               string `json:"bucket,omitempty"`
	KeyPrefix            string `json:"keyPrefix,omitempty"`
	AccessKeyID          string `json:"accessKeyId,omitempty"`
	SecretAccessKey      string `json:"secretAccessKey,omitempty"`
	ForcePathStyle       bool   `json:"forcePathStyle,omitempty"`
	AllowPrivateOutbound bool   `json:"-"` // 运行时由安全配置注入，不序列化入库
	AllowedRoot          string `json:"-"` // 运行时由存储配置注入，限制 local 驱动根目录边界
}

// Driver 统一对象存储接口。
type Driver interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	// PresignGet 生成短时预签名下载链接；返回空字符串表示由服务端直接流式返回。
	PresignGet(ctx context.Context, key string, ttl time.Duration, filename string, forceAttachment bool) (string, error)
}

// New 根据驱动名称构造存储驱动实例。
func New(driver string, cfg Config) (Driver, error) {
	switch driver {
	case DriverLocal:
		return NewLocalWithRoot(cfg.BasePath, cfg.AllowedRoot)
	case DriverS3:
		return NewS3(cfg)
	default:
		return nil, fmt.Errorf("unsupported storage driver: %q", driver)
	}
}
