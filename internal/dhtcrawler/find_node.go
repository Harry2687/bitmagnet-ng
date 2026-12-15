package dhtcrawler

import (
	"context"
	"fmt"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
)

func (c *crawler) getNodesForFindNode(ctx context.Context) {
	for {
		if !c.isPaused() {
			peers := c.kTable.GetOldestNodes(time.Now().Add(-(5 * time.Second)), 10)
			for _, p := range peers {
				select {
				case <-ctx.Done():
					return
				case c.nodesForFindNode.In() <- p:
					continue
				}
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (c *crawler) runFindNode(ctx context.Context) {
	_ = c.nodesForFindNode.Run(ctx, func(p ktable.Node) {
		res, err := c.client.FindNode(ctx, p.Addr(), c.soughtNodeID.Get())
		if err != nil {
			c.kTable.BatchCommand(ktable.DropNode{
				ID:     p.ID(),
				Reason: fmt.Errorf("find_node failed: %w", err),
			})
		} else {
			c.kTable.BatchCommand(ktable.PutNode{
				ID:      p.ID(),
				Addr:    p.Addr(),
				Options: []ktable.NodeOption{ktable.NodeResponded()},
			})
			// bound sending discovered nodes so a full channel cannot stall find_node workers
			timeoutCtx, cancel := context.WithTimeout(ctx, time.Second)

			for _, n := range res.Nodes {
				select {
				case <-timeoutCtx.Done():
					cancel()
					return
				case c.discoveredNodes.In() <- ktable.NewNode(n.ID, n.Addr):
					continue
				}
			}

			cancel()
		}
	})
}
