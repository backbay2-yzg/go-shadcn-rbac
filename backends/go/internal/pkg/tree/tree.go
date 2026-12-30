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

// PruneEmptyDirs 递归裁剪无子节点的目录节点（供菜单树与权限选项树复用）。
func PruneEmptyDirs[T any](nodes []*T, isDir func(*T) bool, getChildren func(*T) []*T, setChildren func(*T, []*T)) []*T {
	out := make([]*T, 0, len(nodes))
	for _, n := range nodes {
		children := getChildren(n)
		if len(children) > 0 {
			children = PruneEmptyDirs(children, isDir, getChildren, setChildren)
			setChildren(n, children)
		}
		if isDir(n) && len(children) == 0 {
			continue
		}
		out = append(out, n)
	}
	return out
}
