package server

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/responder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type stubSocket struct {
	mu      sync.Mutex
	sent    []netip.AddrPort
	sentRaw [][]byte
}

func (*stubSocket) Open(netip.AddrPort) error {
	return nil
}

func (*stubSocket) Receive([]byte) (int, netip.AddrPort, error) {
	return 0, netip.AddrPort{}, nil
}

func (s *stubSocket) Send(addr netip.AddrPort, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sent = append(s.sent, addr)
	s.sentRaw = append(s.sentRaw, append([]byte(nil), data...))

	return nil
}

func (*stubSocket) Close() error {
	return nil
}

type fixedIDIssuer struct {
	id string
}

func (f fixedIDIssuer) Issue() string {
	return f.id
}

func TestServerHandleResponseHardening(t *testing.T) {
	t.Parallel()

	targetAddr := netip.MustParseAddrPort("198.51.100.10:6881")
	spoofAddr := netip.MustParseAddrPort("198.51.100.99:6881")
	mappedTargetAddr := netip.MustParseAddrPort("[::ffff:198.51.100.10]:6881")

	t.Run("ignores responses from mismatched peer address and accepts unmapped match", func(t *testing.T) {
		t.Parallel()

		s := &server{
			socket:       &stubSocket{},
			queries:      make(map[queryKey]chan dht.RecvMsg),
			queryTimeout: time.Second,
			idIssuer:     fixedIDIssuer{id: "tx1"},
			logger:       zap.NewNop().Sugar(),
		}

		resCh := make(chan dht.RecvMsg, 1)
		errCh := make(chan error, 1)

		go func() {
			r, err := s.Query(t.Context(), targetAddr, dht.QPing, dht.MsgArgs{ID: protocol.ID{1}})
			if err != nil {
				errCh <- err
				return
			}

			resCh <- r
		}()

		require.Eventually(t, func() bool {
			s.mutex.Lock()
			defer s.mutex.Unlock()

			return len(s.queries) == 1
		}, time.Second, 5*time.Millisecond)

		// Spoofed reply with identical transaction ID from a different address must be ignored.
		s.handleResponse(dht.RecvMsg{
			From: spoofAddr,
			Msg: dht.Msg{
				T: "tx1",
				Y: dht.YResponse,
				R: &dht.Return{ID: protocol.ID{0xFF}},
			},
		})

		select {
		case unexpected := <-resCh:
			t.Fatalf("unexpectedly accepted spoofed response: %+v", unexpected)
		case <-time.After(30 * time.Millisecond):
		}

		// Real reply arriving via IPv4-in-IPv6 mapped address must match and succeed.
		s.handleResponse(dht.RecvMsg{
			From: mappedTargetAddr,
			Msg: dht.Msg{
				T: "tx1",
				Y: dht.YResponse,
				R: &dht.Return{ID: protocol.ID{0x42}},
			},
		})

		select {
		case err := <-errCh:
			require.NoError(t, err)
		case res := <-resCh:
			assert.Equal(t, protocol.ID{0x42}, res.Msg.R.ID)
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for valid response")
		}
	})

	t.Run("drops duplicate responses non-blockingly", func(t *testing.T) {
		t.Parallel()

		s := &server{
			queries: make(map[queryKey]chan dht.RecvMsg),
			logger:  zap.NewNop().Sugar(),
		}
		key := queryKey{addr: targetAddr, transactionID: "dup"}
		ch := make(chan dht.RecvMsg, 1)
		s.queries[key] = ch

		reply := dht.RecvMsg{
			From: targetAddr,
			Msg: dht.Msg{
				T: "dup",
				Y: dht.YResponse,
				R: &dht.Return{ID: protocol.ID{0x11}},
			},
		}

		// First reply delivers; subsequent duplicates must return immediately without blocking.
		s.handleResponse(reply)
		s.handleResponse(reply)
		s.handleResponse(reply)

		assert.Len(t, ch, 1)
		assert.Empty(t, s.queries)
	})

	t.Run("bounds incoming query queue and drops excess non-blockingly", func(t *testing.T) {
		t.Parallel()

		s := &server{
			queries:    make(map[queryKey]chan dht.RecvMsg),
			queryQueue: make(chan dht.RecvMsg, 2),
			logger:     zap.NewNop().Sugar(),
		}

		queryMsg := dht.RecvMsg{
			From: targetAddr,
			Msg:  dht.Msg{T: "q1", Y: dht.YQuery, Q: dht.QPing},
		}

		for range 10 {
			s.dispatchIncoming(t.Context(), queryMsg)
		}

		assert.Len(t, s.queryQueue, 2)
	})

	t.Run("handles error reply with missing E field without typed-nil panic", func(t *testing.T) {
		t.Parallel()

		s := &server{
			socket:       &stubSocket{},
			queries:      make(map[queryKey]chan dht.RecvMsg),
			queryTimeout: time.Second,
			idIssuer:     fixedIDIssuer{id: "err1"},
			logger:       zap.NewNop().Sugar(),
		}

		errCh := make(chan error, 1)

		go func() {
			_, err := s.Query(t.Context(), targetAddr, dht.QPing, dht.MsgArgs{ID: protocol.ID{1}})
			errCh <- err
		}()

		require.Eventually(t, func() bool {
			s.mutex.Lock()
			defer s.mutex.Unlock()

			return len(s.queries) == 1
		}, time.Second, 5*time.Millisecond)

		s.handleResponse(dht.RecvMsg{
			From: targetAddr,
			Msg: dht.Msg{
				T: "err1",
				Y: dht.YError,
				E: nil,
			},
		})

		select {
		case err := <-errCh:
			require.Error(t, err)
			assert.NotEmpty(t, err.Error())
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for error response")
		}
	})

	t.Run("handleQuery sets YError on error and suppresses ErrTooManyRequests", func(t *testing.T) {
		t.Parallel()

		sock := &stubSocket{}
		s := &server{
			socket:           sock,
			queries:          make(map[queryKey]chan dht.RecvMsg),
			responderTimeout: time.Second,
			logger:           zap.NewNop().Sugar(),
			responder: stubResponder(func(context.Context, dht.RecvMsg) (dht.Return, error) {
				return dht.Return{}, responder.ErrTooManyRequests
			}),
		}

		s.handleQuery(t.Context(), dht.RecvMsg{
			From: targetAddr,
			Msg:  dht.Msg{T: "rl", Y: dht.YQuery, Q: dht.QPing},
		})

		assert.Empty(t, sock.sent)

		s.responder = stubResponder(func(context.Context, dht.RecvMsg) (dht.Return, error) {
			return dht.Return{}, responder.ErrMissingArguments
		})

		s.handleQuery(t.Context(), dht.RecvMsg{
			From: targetAddr,
			Msg:  dht.Msg{T: "bad", Y: dht.YQuery, Q: dht.QPing},
		})

		require.Len(t, sock.sentRaw, 1)
		assert.Contains(t, string(sock.sentRaw[0]), "1:y1:e")
	})

	t.Run("stop is idempotent", func(t *testing.T) {
		t.Parallel()

		sock, err := newSocket(false)
		require.NoError(t, err)

		s := &server{
			stopped:          make(chan struct{}),
			localAddr:        netip.MustParseAddrPort("127.0.0.1:0"),
			socket:           sock,
			queries:          make(map[queryKey]chan dht.RecvMsg),
			queryWorkers:     2,
			queryQueueSize:   8,
			queryTimeout:     time.Second,
			responderTimeout: time.Second,
			idIssuer:         fixedIDIssuer{id: "t"},
			logger:           zap.NewNop().Sugar(),
		}

		require.NoError(t, s.start())
		s.stop()
		s.stop()
	})
}

type stubResponder func(context.Context, dht.RecvMsg) (dht.Return, error)

func (f stubResponder) Respond(ctx context.Context, msg dht.RecvMsg) (dht.Return, error) {
	return f(ctx, msg)
}
