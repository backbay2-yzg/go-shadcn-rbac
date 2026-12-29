package ctxkit

import (
	"context"

	"rbac/server/internal/pkg/types"
)

type ctxKey int

const (
	keyTenant ctxKey = iota
	keyIdentity
	keySkipTenant
	keyRequestID
	keyIsPlatform
)

// Identity 当前登录主体（来自 JWT）。
type Identity struct {
	TenantID  types.ID
	UserID    types.ID
	SessionID types.ID
	Username  string
}

// WithTenant 设置当前租户。
func WithTenant(ctx context.Context, id types.ID) context.Context {
	return context.WithValue(ctx, keyTenant, id)
}

// TenantID 获取当前租户。
func TenantID(ctx context.Context) (types.ID, bool) {
	v, ok := ctx.Value(keyTenant).(types.ID)
	return v, ok && v != 0
}

// MustTenantID 获取当前租户，不存在时返回 0。
func MustTenantID(ctx context.Context) types.ID {
	v, _ := TenantID(ctx)
	return v
}

// WithIdentity 设置登录主体，同时设置租户。
func WithIdentity(ctx context.Context, id *Identity) context.Context {
	ctx = context.WithValue(ctx, keyIdentity, id)
	return WithTenant(ctx, id.TenantID)
}

// IdentityFrom 获取登录主体。
func IdentityFrom(ctx context.Context) *Identity {
	v, _ := ctx.Value(keyIdentity).(*Identity)
	return v
}

// UserID 当前用户 ID，未登录返回 0。
func UserID(ctx context.Context) types.ID {
	if id := IdentityFrom(ctx); id != nil {
		return id.UserID
	}
	return 0
}

// SkipTenant 关闭自动租户过滤。仅用于平台级跨租户操作，调用处必须注释原因。
func SkipTenant(ctx context.Context) context.Context {
	return context.WithValue(ctx, keySkipTenant, true)
}

// IsSkipTenant 是否关闭了自动租户过滤。
func IsSkipTenant(ctx context.Context) bool {
	v, _ := ctx.Value(keySkipTenant).(bool)
	return v
}

// WithRequestID 设置请求 ID。
func WithRequestID(ctx context.Context, rid string) context.Context {
	return context.WithValue(ctx, keyRequestID, rid)
}

// RequestID 获取请求 ID。
func RequestID(ctx context.Context) string {
	v, _ := ctx.Value(keyRequestID).(string)
	return v
}
