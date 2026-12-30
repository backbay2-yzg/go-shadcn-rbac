package db

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"gorm.io/gorm"

	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/types"
)

func TestEnsureMySQLParam(t *testing.T) {
	cases := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "password contains question mark without query params",
			dsn:  "root:p?ss@tcp(127.0.0.1:3306)/rbac",
			want: "root:p?ss@tcp(127.0.0.1:3306)/rbac?multiStatements=true",
		},
		{
			name: "password contains question mark with existing query params",
			dsn:  "root:p?ss@tcp(127.0.0.1:3306)/rbac?parseTime=true",
			want: "root:p?ss@tcp(127.0.0.1:3306)/rbac?parseTime=true&multiStatements=true",
		},
		{
			name: "already has param",
			dsn:  "root:pass@tcp(127.0.0.1:3306)/rbac?charset=utf8mb4&multiStatements=true",
			want: "root:pass@tcp(127.0.0.1:3306)/rbac?charset=utf8mb4&multiStatements=true",
		},
		{
			name: "similar param prefix does not suppress",
			dsn:  "root:pass@tcp(127.0.0.1:3306)/rbac?x_multiStatements=false",
			want: "root:pass@tcp(127.0.0.1:3306)/rbac?x_multiStatements=false&multiStatements=true",
		},
	}
	for _, tc := range cases {
		if got := ensureMySQLParam(tc.dsn, "multiStatements", "true"); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSetTenantInMap(t *testing.T) {
	tid := types.ID(42)

	mAny := map[string]any{}
	if !setTenantInMap(reflect.ValueOf(mAny), "tenant_id", tid) || mAny["tenant_id"] != tid {
		t.Fatalf("expected map[string]any to accept types.ID, got %#v", mAny)
	}

	mInt64 := map[string]int64{}
	if !setTenantInMap(reflect.ValueOf(mInt64), "tenant_id", tid) || mInt64["tenant_id"] != 42 {
		t.Fatalf("expected map[string]int64 convertible acceptance, got %#v", mInt64)
	}

	// map[string]string must NOT silently convert int64(42) to rune "*"
	mStr := map[string]string{}
	if setTenantInMap(reflect.ValueOf(mStr), "tenant_id", tid) {
		t.Fatalf("expected map[string]string rejected, got %#v", mStr)
	}

	var nilMap map[string]any
	if setTenantInMap(reflect.ValueOf(nilMap), "tenant_id", tid) {
		t.Fatal("expected nil map rejected")
	}
}

func TestTenantPluginRawTableFailClosedAndSkipReset(t *testing.T) {
	ctx := ctxkit.WithTenant(context.Background(), types.ID(10))
	tx := &gorm.DB{
		Config: &gorm.Config{},
		Statement: &gorm.Statement{
			Context: ctx,
			Table:   "sys_user",
			Schema:  nil,
		},
	}
	tenantWhere(tx)
	if !errors.Is(tx.Error, ErrTenantMissing) {
		t.Fatalf("expected ErrTenantMissing for raw Table without SkipTenant, got %v", tx.Error)
	}

	// Explicit SkipTenant permits raw Table
	skipTx := &gorm.DB{
		Config: &gorm.Config{},
		Statement: &gorm.Statement{
			Context: ctxkit.SkipTenant(ctx),
			Table:   "sys_user",
			Schema:  nil,
		},
	}
	tenantWhere(skipTx)
	if skipTx.Error != nil {
		t.Fatalf("expected SkipTenant to allow raw Table, got %v", skipTx.Error)
	}

	// WithTenant must clear upstream SkipTenant so it never leaks
	reScoped := ctxkit.WithTenant(ctxkit.SkipTenant(ctx), types.ID(20))
	if ctxkit.IsSkipTenant(reScoped) {
		t.Fatal("expected WithTenant to clear SkipTenant flag")
	}
	reScopedTx := &gorm.DB{
		Config: &gorm.Config{},
		Statement: &gorm.Statement{
			Context: reScoped,
			Table:   "sys_user",
			Schema:  nil,
		},
	}
	tenantFill(reScopedTx)
	if !errors.Is(reScopedTx.Error, ErrTenantMissing) {
		t.Fatalf("expected re-scoped raw Table create to fail closed with ErrTenantMissing, got %v", reScopedTx.Error)
	}
}
