package apilog

import (
	"context"
	"sync/atomic"
	"testing"

	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/types"
)

func TestWriterEnqueueAndDrain(t *testing.T) {
	var count atomic.Int32
	var lastTenant atomic.Int64
	w := newWriterWithPersist(16, 2, func(ctx context.Context, rec *model.APIAccessLog) error {
		count.Add(1)
		lastTenant.Store(int64(ctxkit.MustTenantID(ctx)))
		return nil
	})
	for i := 0; i < 10; i++ {
		if !w.Enqueue(types.ID(42), &model.APIAccessLog{Path: "/api/v1/test"}) {
			t.Fatalf("enqueue %d failed", i)
		}
	}
	w.Close()
	w.Close() // idempotent
	if got := count.Load(); got != 10 {
		t.Fatalf("persisted = %d, want 10", got)
	}
	if got := lastTenant.Load(); got != 42 {
		t.Fatalf("tenant = %d, want 42", got)
	}
	if w.Enqueue(types.ID(1), &model.APIAccessLog{Path: "/after-close"}) {
		t.Fatal("enqueue after Close should return false")
	}
	if w.Dropped() == 0 {
		t.Fatal("expected dropped count > 0 after Close")
	}
}

func TestOperWriterEnqueueAndDrain(t *testing.T) {
	var count atomic.Int32
	var lastTenant atomic.Int64
	w := newOperWriterWithPersist(16, 2, func(ctx context.Context, rec *model.OperationLog) error {
		count.Add(1)
		lastTenant.Store(int64(ctxkit.MustTenantID(ctx)))
		return nil
	})
	for i := 0; i < 8; i++ {
		if !w.Enqueue(types.ID(7), &model.OperationLog{Operation: "createUser"}) {
			t.Fatalf("enqueue %d failed", i)
		}
	}
	w.Close()
	w.Close() // idempotent
	if got := count.Load(); got != 8 {
		t.Fatalf("persisted = %d, want 8", got)
	}
	if got := lastTenant.Load(); got != 7 {
		t.Fatalf("tenant = %d, want 7", got)
	}
	if w.Enqueue(types.ID(7), &model.OperationLog{Operation: "afterClose"}) {
		t.Fatal("enqueue after Close should return false")
	}
	if w.Dropped() == 0 {
		t.Fatal("expected dropped count > 0 after Close")
	}
}
