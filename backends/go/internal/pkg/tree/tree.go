package tree

import (
	"cmp"
	"slices"

	"rbac/server/internal/pkg/types"
)

// Node 可组成树的节点。
type Node[T any] interface {
	*T
	NodeID() types.ID
	NodeParentID() types.ID
	NodeSort() int
	AddChild(child *T)
}

// Build 由扁平列表构建树：父节点不在列表中的节点作为根节点。按 sort、id 排序。
func Build[T any, P Node[T]](items []P) []P {
	slices.SortStableFunc(items, func(a, b P) int {
		if c := cmp.Compare(a.NodeSort(), b.NodeSort()); c != 0 {
			return c
		}
		return cmp.Compare(a.NodeID(), b.NodeID())
	})
	byID := make(map[types.ID]P, len(items))
	for _, it := range items {
		byID[it.NodeID()] = it
	}
	roots := make([]P, 0)
	for _, it := range items {
		if p, ok := byID[it.NodeParentID()]; ok && it.NodeParentID() != it.NodeID() {
			p.AddChild((*T)(it))
		} else {
			roots = append(roots, it)
		}
	}
	return roots
}
