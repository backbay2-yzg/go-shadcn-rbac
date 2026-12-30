package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// LocalDriver 本地文件系统存储驱动（零外部依赖默认实现，防路径穿越与符号链接逃逸）。
type LocalDriver struct {
	baseDir  string
	renameMu sync.Mutex // 串行化原子重命名，避免 Windows NTFS 并发覆盖同一路径触发 Access is denied
}

// NewLocal 构造本地存储驱动（不限制上层根目录）。
func NewLocal(basePath string) (*LocalDriver, error) {
	return NewLocalWithRoot(basePath, "")
}

// NewLocalWithRoot 构造本地存储驱动；当 allowedRoot 非空时，强制 basePath 落在 allowedRoot 目录内。
func NewLocalWithRoot(basePath, allowedRoot string) (*LocalDriver, error) {
	if strings.TrimSpace(basePath) == "" {
		basePath = "./uploads"
	}
	abs, err := filepath.Abs(basePath)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(allowedRoot) != "" {
		absRoot, err := filepath.Abs(allowedRoot)
		if err != nil {
			return nil, err
		}
		realRoot, err := evalExistingPath(absRoot)
		if err != nil {
			return nil, err
		}
		realBase, err := evalExistingPath(abs)
		if err != nil {
			return nil, err
		}
		if !isPathWithin(realRoot, realBase) {
			return nil, fmt.Errorf("local storage basePath %q escapes allowed root %q", basePath, allowedRoot)
		}
	}
	return &LocalDriver{baseDir: abs}, nil
}

func isPathWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

// evalExistingPath 沿路径向上找到最深已存在祖先并解析符号链接，再拼回尚未创建的尾路径。
func evalExistingPath(p string) (string, error) {
	cur := filepath.Clean(p)
	var tail []string
	for {
		realPath, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				realPath = filepath.Join(realPath, tail[i])
			}
			return realPath, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func (d *LocalDriver) resolve(key string) (string, error) {
	if strings.TrimSpace(key) == "" || strings.ContainsRune(key, '\x00') {
		return "", fmt.Errorf("invalid object key: %q", key)
	}
	if filepath.IsAbs(key) || filepath.VolumeName(key) != "" {
		return "", fmt.Errorf("object key must be relative: %q", key)
	}
	trimmed := strings.TrimLeft(key, "/\\")
	if trimmed == "" || filepath.IsAbs(trimmed) || filepath.VolumeName(trimmed) != "" {
		return "", fmt.Errorf("invalid object key: %q", key)
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "." || cleaned == "" || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid object key: %q", key)
	}
	full := filepath.Join(d.baseDir, cleaned)
	if !isPathWithin(d.baseDir, full) {
		return "", fmt.Errorf("object key escapes base directory: %q", key)
	}
	baseReal, err := evalExistingPath(d.baseDir)
	if err != nil {
		return "", err
	}
	fullReal, err := evalExistingPath(full)
	if err != nil {
		return "", err
	}
	if !isPathWithin(baseReal, fullReal) {
		return "", fmt.Errorf("object key escapes base directory via symlink: %q", key)
	}
	return full, nil
}

func (d *LocalDriver) Put(ctx context.Context, key string, r io.Reader, _ int64, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := d.resolve(key)
	if err != nil {
		return err
	}
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// 目录创建后再次确认无符号链接逃逸
	if _, err := d.resolve(key); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".upload-*.tmp")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	d.renameMu.Lock()
	err = os.Rename(tmpName, full)
	d.renameMu.Unlock()
	if err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (d *LocalDriver) Get(_ context.Context, key string) (io.ReadCloser, error) {
	full, err := d.resolve(key)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

func (d *LocalDriver) Delete(_ context.Context, key string) error {
	full, err := d.resolve(key)
	if err != nil {
		return err
	}
	err = os.Remove(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (d *LocalDriver) PresignGet(_ context.Context, _ string, _ time.Duration, _ string, _ bool) (string, error) {
	return "", nil
}
