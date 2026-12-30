package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLocalDriver(t *testing.T) {
	dir := t.TempDir()
	d, err := NewLocal(dir)
	if err != nil {
		t.Fatalf("new local: %v", err)
	}
	ctx := context.Background()
	key := "t/1/2026/12/12345.txt"
	if err := d.Put(ctx, key, strings.NewReader("hello rbac"), 10, "text/plain"); err != nil {
		t.Fatalf("put: %v", err)
	}
	rc, err := d.Get(ctx, key)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(got) != "hello rbac" {
		t.Fatalf("got %q, want hello rbac", string(got))
	}
	if u, err := d.PresignGet(ctx, key, time.Minute, "a.txt", false); err != nil || u != "" {
		t.Fatalf("local presign = %q, %v", u, err)
	}
	// Valid filename starting with ".." must be allowed
	if err := d.Put(ctx, "..hidden.txt", strings.NewReader("ok"), 2, "text/plain"); err != nil {
		t.Fatalf("expected ..hidden.txt allowed, got %v", err)
	}
	// Traversal & absolute paths must be rejected
	for _, bad := range []string{"../../escape.txt", "..", "a/../../b.txt", "a\x00b.txt"} {
		if err := d.Put(ctx, bad, strings.NewReader("x"), 1, "text/plain"); err == nil {
			t.Fatalf("expected rejection for key %q", bad)
		}
	}
	// Concurrent puts to same key must not collide on temp file
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := d.Put(ctx, "concurrent.txt", strings.NewReader("payload"), 7, "text/plain"); err != nil {
				t.Errorf("concurrent put failed: %v", err)
			}
		}()
	}
	wg.Wait()

	// AllowedRoot containment
	root := t.TempDir()
	outside := t.TempDir()
	if _, err := NewLocalWithRoot(outside, root); err == nil {
		t.Fatal("expected basePath outside AllowedRoot rejected")
	}
	if _, err := NewLocalWithRoot(filepath.Join(root, "sub"), root); err != nil {
		t.Fatalf("expected basePath inside AllowedRoot accepted: %v", err)
	}

	// Symlink escape check (skip if OS disallows symlink creation without privileges)
	outsideFile := filepath.Join(outside, "secret.txt")
	_ = os.WriteFile(outsideFile, []byte("topsecret"), 0o600)
	linkPath := filepath.Join(dir, "escape-link")
	if err := os.Symlink(outside, linkPath); err == nil {
		if _, err := d.Get(ctx, "escape-link/secret.txt"); err == nil {
			t.Fatal("expected symlink escape to be rejected")
		}
		if err := d.Put(ctx, "escape-link/pwn.txt", strings.NewReader("x"), 1, "text/plain"); err == nil {
			t.Fatal("expected symlink escape Put to be rejected")
		}
	}

	if err := d.Delete(ctx, key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := d.Get(ctx, key); err == nil {
		t.Fatal("expected error after delete")
	}
}

type nonSeekReader struct{ r io.Reader }

func (n nonSeekReader) Read(p []byte) (int, error) { return n.r.Read(p) }

func TestS3DriverSigV4AndPresign(t *testing.T) {
	var mu sync.Mutex
	store := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			store[r.URL.Path] = b
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			b, ok := store[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			delete(store, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	// SSRF blocked when AllowPrivateOutbound is false
	if _, err := NewS3(Config{
		Endpoint:        srv.URL,
		Bucket:          "demo-bucket",
		AccessKeyID:     "AKIA_TEST",
		SecretAccessKey: "SECRET_TEST",
		ForcePathStyle:  true,
	}); err == nil {
		t.Fatal("expected loopback S3 endpoint blocked when AllowPrivateOutbound=false")
	}
	// Invalid bucket blocked
	if _, err := NewS3(Config{
		Endpoint:             srv.URL,
		Bucket:               "bad/bucket",
		AccessKeyID:          "AKIA_TEST",
		SecretAccessKey:      "SECRET_TEST",
		AllowPrivateOutbound: true,
	}); err == nil {
		t.Fatal("expected invalid S3 bucket rejected")
	}

	d, err := NewS3(Config{
		Endpoint:             srv.URL,
		Region:               "us-east-1",
		Bucket:               "demo-bucket",
		AccessKeyID:          "AKIA_TEST",
		SecretAccessKey:      "SECRET_TEST",
		ForcePathStyle:       true,
		AllowPrivateOutbound: true,
	})
	if err != nil {
		t.Fatalf("new s3: %v", err)
	}
	ctx := context.Background()
	key := "t/1/2026/12/999.svg"
	if err := d.Put(ctx, key, bytes.NewReader([]byte("<svg/>")), 6, "image/svg+xml"); err != nil {
		t.Fatalf("s3 put seekable: %v", err)
	}
	// Non-seekable unknown-size Put spills cleanly
	if err := d.Put(ctx, "t/1/2026/12/stream.txt", nonSeekReader{strings.NewReader("streamed")}, -1, "text/plain"); err != nil {
		t.Fatalf("s3 put streaming: %v", err)
	}
	// Zero-byte Put must send http.NoBody (no chunked transfer error)
	if err := d.Put(ctx, "t/1/2026/12/empty.txt", nonSeekReader{strings.NewReader("")}, 0, "text/plain"); err != nil {
		t.Fatalf("s3 put empty: %v", err)
	}
	// Declared size smaller than actual payload must fail rather than silently truncating
	if err := d.Put(ctx, "t/1/2026/12/over.txt", nonSeekReader{strings.NewReader("12345")}, 3, "text/plain"); err == nil {
		t.Fatal("expected error when payload exceeds declared size")
	}
	rc, err := d.Get(ctx, key)
	if err != nil {
		t.Fatalf("s3 get: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(got) != "<svg/>" {
		t.Fatalf("s3 got %q", string(got))
	}

	// PresignGet with forceAttachment=true & empty filename MUST still emit attachment
	pEmpty, err := d.PresignGet(ctx, key, 500*time.Millisecond, "", true)
	if err != nil {
		t.Fatalf("presign empty: %v", err)
	}
	uEmpty, err := url.Parse(pEmpty)
	if err != nil {
		t.Fatalf("parse presign: %v", err)
	}
	if uEmpty.Query().Get("response-content-disposition") != "attachment" {
		t.Fatalf("expected attachment disposition even for empty filename, got %q", uEmpty.Query().Get("response-content-disposition"))
	}
	if uEmpty.Query().Get("X-Amz-Expires") != "1" {
		t.Fatalf("expected sub-second ttl clamped to X-Amz-Expires=1, got %q", uEmpty.Query().Get("X-Amz-Expires"))
	}

	// PresignGet sanitizes CRLF, quotes, and UTF-8
	presigned, err := d.PresignGet(ctx, key, 5*time.Minute, "报告\"\r\n;x.svg", true)
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	uPre, _ := url.Parse(presigned)
	disp := uPre.Query().Get("response-content-disposition")
	if strings.ContainsAny(disp, "\r\n") || !strings.HasPrefix(disp, `attachment; filename="`) || !strings.Contains(disp, "filename*=UTF-8''") {
		t.Fatalf("unexpected sanitized disposition: %q", disp)
	}

	// Uppercase host normalized to lowercase in SigV4
	dUpper, err := NewS3(Config{
		Endpoint:        "https://S3.Example.COM:443",
		Region:          "us-east-1",
		Bucket:          "demo-bucket",
		AccessKeyID:     "AKIA_TEST",
		SecretAccessKey: "SECRET_TEST",
		ForcePathStyle:  false,
	})
	if err != nil {
		t.Fatalf("NewS3 uppercase: %v", err)
	}
	_, host, _ := dUpper.objectURL("a.txt")
	if host != "demo-bucket.s3.example.com" {
		t.Fatalf("expected lowercase host without :443, got %q", host)
	}

	if err := d.Delete(ctx, key); err != nil {
		t.Fatalf("s3 delete: %v", err)
	}
}

func TestNormalizeKeyPrefix(t *testing.T) {
	good := map[string]string{
		"":               "",
		"  ":             "",
		"/":              "",
		"uploads":        "uploads",
		"/saas/uploads/": "saas/uploads",
		"prod_v1/a.b-c":  "prod_v1/a.b-c",
	}
	for in, want := range good {
		got, err := NormalizeKeyPrefix(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeKeyPrefix(%q) = %q, %v; want %q, nil", in, got, err, want)
		}
	}
	for _, bad := range []string{"../escape", "a/../b", "a//b", "a\\b", "a\nb", "a b", "中文/dir", strings.Repeat("a", 129)} {
		if _, err := NormalizeKeyPrefix(bad); err == nil {
			t.Fatalf("expected NormalizeKeyPrefix(%q) rejected", bad)
		}
	}
}
