package dhtcrawler

import (
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultBootstrapNodesValid(t *testing.T) {
	t.Parallel()

	nodes := NewDefaultConfig().BootstrapNodes
	require.NotEmpty(t, nodes)

	seen := make(map[string]struct{}, len(nodes))

	for _, node := range nodes {
		host, portStr, err := net.SplitHostPort(node)
		require.NoError(t, err, "invalid bootstrap node address: %s", node)
		assert.NotEmpty(t, host, "empty host in bootstrap node: %s", node)

		port, err := strconv.Atoi(portStr)
		require.NoError(t, err, "non-numeric port in bootstrap node: %s", node)
		assert.Positive(t, port)
		assert.LessOrEqual(t, port, 65535)

		_, duplicate := seen[node]
		assert.False(t, duplicate, "duplicate bootstrap node: %s", node)

		seen[node] = struct{}{}
	}
}

func TestDefaultPeerRefreshConfig(t *testing.T) {
	t.Parallel()

	cfg := NewDefaultConfig()
	assert.False(t, cfg.PeerRefreshEnabled)
	assert.Equal(t, defaultPeerRefreshInterval, cfg.PeerRefreshInterval)
	assert.Equal(t, uint(peerRefreshMaxBatchSize), cfg.PeerRefreshBatchSize)
	assert.Equal(t, defaultPeerRefreshStaleAfter, cfg.PeerRefreshStaleAfter)
	assert.False(t, cfg.PeerRefreshReprocessOnChange)
}
