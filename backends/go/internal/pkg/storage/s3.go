package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"rbac/server/internal/pkg/netguard"
	"rbac/server/internal/pkg/security"
	"rbac/server/internal/pkg/strx"
)

const s3MaxMemoryBuffer int64 = 4 << 20 // 4 MiB

// S3Driver 零外部依赖的 S3 兼容协议驱动（AWS SigV4，兼容 AWS S3 / MinIO / R2 / OSS / COS / OBS）。
type S3Driver struct {
	endpoint        *url.URL
	region          string
	bucket          string
	accessKeyID     string
	secretAccessKey string
	forcePathStyle  bool
	client          *http.Client
	now             func() time.Time
}

func NewS3(cfg Config) (*S3Driver, error) {
	rawEndpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	if rawEndpoint == "" {
		return nil, errors.New("s3 endpoint is required")
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, errors.New("s3 bucket is required")
	}
	if err := netguard.ValidateS3Bucket(bucket); err != nil {
		return nil, err
	}
	if _, err := NormalizeKeyPrefix(cfg.KeyPrefix); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return nil, errors.New("s3 accessKeyId and secretAccessKey are required")
	}
	u, err := netguard.ValidateURL(rawEndpoint, cfg.AllowPrivateOutbound)
	if err != nil {
		return nil, fmt.Errorf("invalid s3 endpoint %q: %w", cfg.Endpoint, err)
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}
	return &S3Driver{
		endpoint:        u,
		region:          region,
		bucket:          bucket,
		accessKeyID:     strings.TrimSpace(cfg.AccessKeyID),
		secretAccessKey: cfg.SecretAccessKey,
		forcePathStyle:  cfg.ForcePathStyle,
		client:          netguard.SharedStreamingHTTPClient(30*time.Second, cfg.AllowPrivateOutbound, true),
		now:             func() time.Time { return time.Now().UTC() },
	}, nil
}

func normalizeCanonicalHost(scheme, host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if scheme == "http" && strings.HasSuffix(h, ":80") {
		h = strings.TrimSuffix(h, ":80")
	} else if scheme == "https" && strings.HasSuffix(h, ":443") {
		h = strings.TrimSuffix(h, ":443")
	}
	return h
}

func (d *S3Driver) objectURL(key string) (scheme, host, canonicalURI string) {
	key = strings.TrimLeft(key, "/")
	scheme = strings.ToLower(d.endpoint.Scheme)
	basePath := strings.TrimRight(d.endpoint.Path, "/")
	if d.forcePathStyle {
		host = normalizeCanonicalHost(scheme, d.endpoint.Host)
		canonicalURI = basePath + "/" + awsEscapePath(d.bucket+"/"+key)
		return
	}
	host = normalizeCanonicalHost(scheme, d.bucket+"."+d.endpoint.Host)
	canonicalURI = basePath + "/" + awsEscapePath(key)
	return
}

func (d *S3Driver) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	scheme, host, uri := d.objectURL(key)

	var (
		bodyReader  io.Reader
		bodyLen     int64
		payloadHash string
		cleanupFn   func()
	)
	defer func() {
		if cleanupFn != nil {
			cleanupFn()
		}
	}()

	switch {
	case isReadSeeker(r):
		rs := r.(io.ReadSeeker)
		pos, err := rs.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(h, rs)
		if err != nil {
			return err
		}
		if _, err := rs.Seek(pos, io.SeekStart); err != nil {
			return err
		}
		bodyReader = rs
		bodyLen = n
		payloadHash = hex.EncodeToString(h.Sum(nil))
	case size >= 0 && scheme == "https":
		// HTTPS 下使用标准 UNSIGNED-PAYLOAD 流式上传，零内存缓冲
		bodyReader = r
		bodyLen = size
		payloadHash = "UNSIGNED-PAYLOAD"
	case size >= 0 && size <= s3MaxMemoryBuffer:
		data, err := io.ReadAll(io.LimitReader(r, size+1))
		if err != nil {
			return err
		}
		if int64(len(data)) > size {
			return fmt.Errorf("s3 put %s: payload exceeds declared size %d", key, size)
		}
		bodyReader = bytes.NewReader(data)
		bodyLen = int64(len(data))
		payloadHash = security.SHA256BytesHex(data)
	default:
		// 未知大小或明文 HTTP 大文件：落盘临时文件边读边算 SHA-256，防止 OOM
		tmp, err := os.CreateTemp("", "rbac-s3-put-*")
		if err != nil {
			return err
		}
		tmpName := tmp.Name()
		cleanupFn = func() {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(tmp, h), r)
		if err != nil {
			return err
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return err
		}
		bodyReader = tmp
		bodyLen = n
		payloadHash = hex.EncodeToString(h.Sum(nil))
	}

	if bodyLen == 0 {
		bodyReader = http.NoBody
		if payloadHash == "UNSIGNED-PAYLOAD" {
			payloadHash = security.SHA256Hex("")
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, scheme+"://"+host+uri, bodyReader)
	if err != nil {
		return err
	}
	req.Host = host
	req.ContentLength = bodyLen
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	d.signHeaders(req, host, uri, payloadHash)
	res, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("s3 put %s: status %d: %s", key, res.StatusCode, strx.TruncateUTF8(strings.TrimSpace(string(msg)), 256))
	}
	return nil
}

func isReadSeeker(r io.Reader) bool {
	_, ok := r.(io.ReadSeeker)
	return ok
}

func (d *S3Driver) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	scheme, host, uri := d.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+host+uri, nil)
	if err != nil {
		return nil, err
	}
	req.Host = host
	d.signHeaders(req, host, uri, security.SHA256Hex(""))
	res, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("s3 get %s: status %d: %s", key, res.StatusCode, strx.TruncateUTF8(strings.TrimSpace(string(msg)), 256))
	}
	return res.Body, nil
}

func (d *S3Driver) Delete(ctx context.Context, key string) error {
	scheme, host, uri := d.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, scheme+"://"+host+uri, nil)
	if err != nil {
		return err
	}
	req.Host = host
	d.signHeaders(req, host, uri, security.SHA256Hex(""))
	res, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNotFound && (res.StatusCode < 200 || res.StatusCode >= 300) {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("s3 delete %s: status %d: %s", key, res.StatusCode, strx.TruncateUTF8(strings.TrimSpace(string(msg)), 256))
	}
	return nil
}

func formatAttachmentDisposition(filename string) string {
	// 去除控制字符与路径分隔符，防止响应头注入
	var cleanUTF8 strings.Builder
	for _, r := range filename {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			continue
		}
		cleanUTF8.WriteRune(r)
	}
	name := strings.TrimSpace(cleanUTF8.String())
	if name == "" {
		return "attachment"
	}
	var ascii strings.Builder
	for _, r := range name {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' && r != ';' {
			ascii.WriteRune(r)
		} else {
			ascii.WriteByte('_')
		}
	}
	fallback := strings.TrimSpace(ascii.String())
	if fallback == "" {
		fallback = "download"
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, fallback, awsEscape(name))
}

func (d *S3Driver) PresignGet(_ context.Context, key string, ttl time.Duration, filename string, forceAttachment bool) (string, error) {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	expires := int(ttl.Seconds())
	if expires < 1 {
		expires = 1
	}
	if expires > 7*24*3600 {
		expires = 7 * 24 * 3600
	}
	now := d.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, d.region)

	scheme, host, uri := d.objectURL(key)
	q := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    d.accessKeyID + "/" + scope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       strconv.Itoa(expires),
		"X-Amz-SignedHeaders": "host",
	}
	if forceAttachment {
		q["response-content-disposition"] = formatAttachmentDisposition(filename)
	}
	canonicalQuery := buildCanonicalQuery(q)
	canonicalHeaders := "host:" + host + "\n"
	canonicalReq := strings.Join([]string{
		http.MethodGet,
		uri,
		canonicalQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		security.SHA256Hex(canonicalReq),
	}, "\n")
	sig := hex.EncodeToString(hmacSHA256(d.signingKey(dateStamp), stringToSign))
	return fmt.Sprintf("%s://%s%s?%s&X-Amz-Signature=%s", scheme, host, uri, canonicalQuery, sig), nil
}

func (d *S3Driver) signHeaders(req *http.Request, host, uri, payloadHash string) {
	now := d.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, d.region)

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalHeaders := "host:" + host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalReq := strings.Join([]string{
		req.Method,
		uri,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		security.SHA256Hex(canonicalReq),
	}, "\n")
	sig := hex.EncodeToString(hmacSHA256(d.signingKey(dateStamp), stringToSign))
	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		d.accessKeyID, scope, signedHeaders, sig)
	req.Header.Set("Authorization", auth)
}

func (d *S3Driver) signingKey(dateStamp string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+d.secretAccessKey), dateStamp)
	kRegion := hmacSHA256(kDate, d.region)
	kService := hmacSHA256(kRegion, "s3")
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func awsEscape(s string) string {
	// RFC 3986 unreserved characters: A-Z a-z 0-9 - _ . ~
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func awsEscapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		parts[i] = awsEscape(seg)
	}
	return strings.Join(parts, "/")
}

func buildCanonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = awsEscape(k) + "=" + awsEscape(params[k])
	}
	return strings.Join(parts, "&")
}
