package server

import (
	"testing"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/queue/handler"
	"github.com/stretchr/testify/assert"
)

func TestServerHandler_LeaseDuration(t *testing.T) {
	t.Parallel()

	short := serverHandler{
		Handler: handler.Handler{JobTimeout: 30 * time.Second},
	}
	assert.Equal(t, minLeaseDuration, short.leaseDuration())

	long := serverHandler{
		Handler: handler.Handler{JobTimeout: 5 * time.Minute},
	}
	assert.Equal(t, 5*time.Minute+leaseGracePeriod, long.leaseDuration())
}
