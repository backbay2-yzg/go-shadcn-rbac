package apilog

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/types"
)

// Entry 一条待异步落库的 API 访问日志。
type Entry struct {
	TenantID types.ID
	Record   *model.APIAccessLog
}

// Writer 有界异步 API 访问日志写入器，避免慢写阻塞 HTTP 响应，支持停机排空。
type Writer struct {
	ch        chan Entry
	wg        sync.WaitGroup
	mu        sync.RWMutex
	closed    bool
	closeOnce sync.Once
	dropped   atomic.Uint64
	persistFn func(ctx context.Context, rec *model.APIAccessLog) error
}

// NewWriter 启动指定缓冲大小与工作协程数的日志写入器。
func NewWriter(bufferSize, workers int) *Writer {
	return newWriterWithPersist(bufferSize, workers, defaultPersist)
}

func newWriterWithPersist(bufferSize, workers int, fn func(ctx context.Context, rec *model.APIAccessLog) error) *Writer {
	if bufferSize <= 0 {
		bufferSize = 1024
	}
	if workers <= 0 {
		workers = 2
	}
	w := &Writer{
		ch:        make(chan Entry, bufferSize),
		persistFn: fn,
	}
	for i := 0; i < workers; i++ {
		w.wg.Add(1)
		go w.run()
	}
	return w
}

func defaultPersist(ctx context.Context, rec *model.APIAccessLog) error {
	if !db.Ready() {
		return nil
	}
	return db.From(ctx).Create(rec).Error
}

func (w *Writer) run() {
	defer w.wg.Done()
	for entry := range w.ch {
		if entry.Record == nil {
			continue
		}
		ctx := ctxkit.WithTenant(context.Background(), entry.TenantID)
		if err := w.persistFn(ctx, entry.Record); err != nil {
			slog.Warn("write api access log failed", "error", err)
		}
	}
}

// Enqueue 非阻塞投递日志；缓冲满或已关闭时丢弃并计数，绝不阻塞请求路径。
func (w *Writer) Enqueue(tenantID types.ID, rec *model.APIAccessLog) bool {
	if w == nil || rec == nil {
		return false
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		w.dropped.Add(1)
		return false
	}
	select {
	case w.ch <- Entry{TenantID: tenantID, Record: rec}:
		return true
	default:
		w.dropped.Add(1)
		return false
	}
}

// Dropped 返回因缓冲满或关闭丢弃的日志数量。
func (w *Writer) Dropped() uint64 {
	if w == nil {
		return 0
	}
	return w.dropped.Load()
}

// Close 关闭入队并等待所有已入队日志排空落库。
func (w *Writer) Close() {
	if w == nil {
		return
	}
	w.closeOnce.Do(func() {
		w.mu.Lock()
		w.closed = true
		close(w.ch)
		w.mu.Unlock()
		w.wg.Wait()
	})
}

// OperEntry 一条待异步落库的操作审计日志。
type OperEntry struct {
	TenantID types.ID
	Record   *model.OperationLog
}

// OperWriter 有界异步操作日志写入器，支持优雅停机排空。
type OperWriter struct {
	ch        chan OperEntry
	wg        sync.WaitGroup
	mu        sync.RWMutex
	closed    bool
	closeOnce sync.Once
	dropped   atomic.Uint64
	persistFn func(ctx context.Context, rec *model.OperationLog) error
}

// NewOperWriter 启动指定缓冲大小与工作协程数的操作日志写入器。
func NewOperWriter(bufferSize, workers int) *OperWriter {
	return newOperWriterWithPersist(bufferSize, workers, defaultOperPersist)
}

func newOperWriterWithPersist(bufferSize, workers int, fn func(ctx context.Context, rec *model.OperationLog) error) *OperWriter {
	if bufferSize <= 0 {
		bufferSize = 1024
	}
	if workers <= 0 {
		workers = 2
	}
	w := &OperWriter{
		ch:        make(chan OperEntry, bufferSize),
		persistFn: fn,
	}
	for i := 0; i < workers; i++ {
		w.wg.Add(1)
		go w.run()
	}
	return w
}

func defaultOperPersist(ctx context.Context, rec *model.OperationLog) error {
	if !db.Ready() {
		return nil
	}
	return db.From(ctx).Create(rec).Error
}

func (w *OperWriter) run() {
	defer w.wg.Done()
	for entry := range w.ch {
		if entry.Record == nil {
			continue
		}
		ctx := ctxkit.WithTenant(context.Background(), entry.TenantID)
		if err := w.persistFn(ctx, entry.Record); err != nil {
			slog.Warn("write operation log failed", "error", err)
		}
	}
}

// Enqueue 非阻塞投递操作日志；缓冲满或已关闭时丢弃并计数。
func (w *OperWriter) Enqueue(tenantID types.ID, rec *model.OperationLog) bool {
	if w == nil || rec == nil {
		return false
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		w.dropped.Add(1)
		return false
	}
	select {
	case w.ch <- OperEntry{TenantID: tenantID, Record: rec}:
		return true
	default:
		w.dropped.Add(1)
		return false
	}
}

// Dropped 返回因缓冲满或关闭丢弃的操作日志数量。
func (w *OperWriter) Dropped() uint64 {
	if w == nil {
		return 0
	}
	return w.dropped.Load()
}

// Close 关闭入队并等待所有已入队操作日志排空落库。
func (w *OperWriter) Close() {
	if w == nil {
		return
	}
	w.closeOnce.Do(func() {
		w.mu.Lock()
		w.closed = true
		close(w.ch)
		w.mu.Unlock()
		w.wg.Wait()
	})
}
