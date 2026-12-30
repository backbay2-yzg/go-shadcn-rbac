package tree

import (
	"testing"

	"rbac/server/internal/pkg/types"
)

type sampleNode struct {
	id       types.ID
	parentID types.ID
	sort     int
	isDir    bool
	children []*sampleNode
}

func (n *sampleNode) NodeID() types.ID          { return n.id }
func (n *sampleNode) NodeParentID() types.ID    { return n.parentID }
func (n *sampleNode) NodeSort() int             { return n.sort }
func (n *sampleNode) AddChild(c *sampleNode)    { n.children = append(n.children, c) }

func TestPruneEmptyDirs(t *testing.T) {
	nodes := Build([]*sampleNode{
		{id: 1, parentID: 0, isDir: true},
		{id: 2, parentID: 1, isDir: true}, // empty nested dir
		{id: 3, parentID: 0, isDir: true},
		{id: 4, parentID: 3, isDir: false}, // leaf menu
	})
	pruned := PruneEmptyDirs(
		nodes,
		func(n *sampleNode) bool { return n.isDir },
		func(n *sampleNode) []*sampleNode { return n.children },
		func(n *sampleNode, c []*sampleNode) { n.children = c },
	)
	if len(pruned) != 1 || pruned[0].id != 3 || len(pruned[0].children) != 1 || pruned[0].children[0].id != 4 {
		t.Fatalf("unexpected pruned tree: %+v", pruned)
	}
}
