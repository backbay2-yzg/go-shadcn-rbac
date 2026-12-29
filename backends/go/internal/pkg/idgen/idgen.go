package idgen

import (
	"sync"

	"github.com/bwmarrin/snowflake"

	"rbac/server/internal/pkg/types"
)

var (
	node *snowflake.Node
	once sync.Once
)

// Init 初始化雪花节点；多实例部署时每个实例的 nodeID 必须不同（0-1023）。
func Init(nodeID int64) error {
	var err error
	once.Do(func() {
		node, err = snowflake.NewNode(nodeID)
	})
	return err
}

// Next 生成新 ID。
func Next() types.ID {
	if node == nil {
		_ = Init(1)
	}
	return types.ID(node.Generate().Int64())
}
