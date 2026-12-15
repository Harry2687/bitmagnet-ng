package dhtcrawler

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
)

func (c *crawler) runPing(ctx context.Context) {
	_ = c.nodesForPing.Run(ctx, func(n ktable.Node) {
		if n.Dropped() || n.Time().After(time.Now().Add(-c.oldPeerThreshold)) {
			// Either the node was already dropped or it succeeded after being added to the channel.
			// In either case we can continue.
			return
		}

		res, err := c.client.Ping(ctx, n.Addr())

		nodeID := n.ID()

		if err == nil {
			if !nodeID.IsZero() && nodeID != res.ID {
				err = errors.New("node responded with a mismatching ID")
			} else {
				nodeID = res.ID
			}
		}

		if err != nil {
			if !nodeID.IsZero() {
				c.kTable.BatchCommand(ktable.DropNode{
					ID:     nodeID,
					Reason: fmt.Errorf("failed to respond to ping: %w", err),
				})
			} else if n.Addr().IsValid() {
				c.kTable.BatchCommand(ktable.DropAddr{
					Addr:   n.Addr().Addr(),
					Reason: fmt.Errorf("failed to respond to ping: %w", err),
				})
			}
		} else {
			c.kTable.BatchCommand(ktable.PutNode{
				ID:      nodeID,
				Addr:    n.Addr(),
				Options: []ktable.NodeOption{ktable.NodeResponded()},
			})
		}
	})
}

// getOldNodes periodically adds the oldest nodes from the routing table to the nodesForPing channel,
// so they can be pruned from the routing table if no longer responsive.
func (c *crawler) getOldNodes(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(c.getOldestNodesInterval):
			if c.isPaused() {
				continue
			}

			for _, p := range c.kTable.GetOldestNodes(time.Now().Add(-c.oldPeerThreshold), 0) {
				select {
				case <-ctx.Done():
					return
				case c.nodesForPing.In() <- p:
					continue
				}
			}
		}
	}
}
