package perm

import (
	"context"
	"testing"

	"rbac/server/internal/infra/cache"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/types"
)

func TestSnapshotMFASetupAndSubsetGuards(t *testing.T) {
	snap := &Snapshot{
		UserID:      10,
		DeptID:      100,
		RequireMFA:  true,
		MFAEnabled:  false,
		RoleCodes:   []string{"editor"},
		PermIDs:     []types.ID{1000, 1001},
		Codes:       []string{"system:user:list"},
		DataDeptIDs: []types.ID{100, 101},
		DataSelf:    true,
	}
	if !snap.MFASetupRequired(true) {
		t.Fatal("expected MFASetupRequired when mfa feature enabled, RequireMFA=true, MFAEnabled=false")
	}
	if snap.MFASetupRequired(false) {
		t.Fatal("expected MFASetupRequired=false when mfa feature disabled")
	}
	snap.MFAEnabled = true
	if snap.MFASetupRequired(true) {
		t.Fatal("expected MFASetupRequired=false once MFAEnabled=true")
	}

	// Perm subset check
	if err := CheckPermIDsSubset(snap, []types.ID{1000}); err != nil {
		t.Fatalf("subset perm should succeed: %v", err)
	}
	if err := CheckPermIDsSubset(snap, []types.ID{1000, 9999}); err == nil {
		t.Fatal("superset perm should be rejected")
	}

	// DataScope subset check
	ctx := context.Background()
	if err := CheckDataScopeSubset(ctx, snap, model.DataScopeAll, nil); err == nil {
		t.Fatal("non-DataAll operator must not grant DataScopeAll")
	}
	if err := CheckDataScopeSubset(ctx, snap, model.DataScopeCustom, []types.ID{100, 101}); err != nil {
		t.Fatalf("subset custom depts should pass: %v", err)
	}
	if err := CheckDataScopeSubset(ctx, snap, model.DataScopeCustom, []types.ID{100, 200}); err == nil {
		t.Fatal("outside custom dept should be rejected")
	}
	if err := CheckDataScopeSubset(ctx, snap, model.DataScopeSelf, nil); err != nil {
		t.Fatalf("DataScopeSelf should pass: %v", err)
	}

	// Self-only operator cannot grant dept or dept_and_child
	selfOnly := &Snapshot{UserID: 20, DataSelf: true}
	if err := CheckDataScopeSubset(ctx, selfOnly, model.DataScopeDept, nil); err == nil {
		t.Fatal("self-only operator must not grant DataScopeDept")
	}
	if err := CheckDataScopeSubset(ctx, selfOnly, model.DataScopeDeptAndChild, nil); err == nil {
		t.Fatal("self-only operator must not grant DataScopeDeptAndChild")
	}
}

func TestHasActiveAncestorChainAndBumpAllO1(t *testing.T) {
	byID := map[types.ID]model.Permission{
		1: {Base: model.Base{ID: 1}, ParentID: 0, Type: model.PermDir},
		2: {Base: model.Base{ID: 2}, ParentID: 1, Type: model.PermMenu},
		3: {Base: model.Base{ID: 3}, ParentID: 2, Type: model.PermButton},
		// 10 has missing/disabled parent 9
		10: {Base: model.Base{ID: 10}, ParentID: 9, Type: model.PermMenu},
		11: {Base: model.Base{ID: 11}, ParentID: 10, Type: model.PermButton},
		// Cycle guard
		20: {Base: model.Base{ID: 20}, ParentID: 21, Type: model.PermDir},
		21: {Base: model.Base{ID: 21}, ParentID: 20, Type: model.PermDir},
	}
	if !hasActiveAncestorChain(byID[3], byID) {
		t.Fatal("active chain 3->2->1->0 should pass")
	}
	if hasActiveAncestorChain(byID[10], byID) {
		t.Fatal("orphan 10 (missing parent 9) should fail")
	}
	if hasActiveAncestorChain(byID[11], byID) {
		t.Fatal("descendant 11 of orphan 10 should fail")
	}
	if hasActiveAncestorChain(byID[20], byID) {
		t.Fatal("cyclic chain 20<->21 should fail")
	}

	// BumpAll must be O(1) via permver:global without touching DB
	c := cache.NewMemory()
	defer c.Close()
	svc := New(c, nil, nil)
	ctx := context.Background()
	v0 := svc.version(ctx, 1)
	if err := svc.BumpAll(ctx); err != nil {
		t.Fatalf("BumpAll: %v", err)
	}
	v1 := svc.version(ctx, 1)
	if v1 == v0 {
		t.Fatalf("expected version to change after BumpAll, both %q", v0)
	}
}
