package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/responder"
	"go.uber.org/zap"
)

const (
	defaultQueryWorkers   = 64
	defaultQueryQueueSize = 1024
)

type Server interface {
	start() error
	stop()
	Query(ctx context.Context, addr netip.AddrPort, q string, args dht.MsgArgs) (dht.RecvMsg, error)
}

type queryKey struct {
	addr          netip.AddrPort
	transactionID string
}

func canonicalAddrPort(addr netip.AddrPort) netip.AddrPort {
	if !addr.IsValid() {
		return addr
	}

	return netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())
}

type server struct {
	stopped          chan struct{}
	stopOnce         sync.Once
	wg               sync.WaitGroup
	mutex            sync.Mutex
	localAddr        netip.AddrPort
	socket           Socket
	queryTimeout     time.Duration
	queries          map[queryKey]chan dht.RecvMsg
	queryWorkers     int
	queryQueueSize   int
	queryQueue       chan dht.RecvMsg
	responder        responder.Responder
	responderTimeout time.Duration
	idIssuer         IDIssuer
	logger           *zap.SugaredLogger
}

func (s *server) start() error {
	if err := s.socket.Open(s.localAddr); err != nil {
		return fmt.Errorf("could not open socket: %w", err)
	}

	workers := s.queryWorkers
	if workers <= 0 {
		workers = defaultQueryWorkers
	}

	queueSize := s.queryQueueSize
	if queueSize <= 0 {
		queueSize = defaultQueryQueueSize
	}

	if s.queryQueue == nil {
		s.queryQueue = make(chan dht.RecvMsg, queueSize)
	}

	ctx, cancel := context.WithCancel(context.Background())

	for range workers {
		s.wg.Add(1)

		go func() {
			defer s.wg.Done()
			s.runQueryWorker(ctx)
		}()
	}

	s.wg.Add(1)

	go func() {
		defer s.wg.Done()
		s.read(ctx)
	}()

	go func() {
		<-s.stopped
		cancel()

		_ = s.socket.Close()
	}()

	return nil
}

func (s *server) stop() {
	s.stopOnce.Do(func() {
		if s.stopped != nil {
			close(s.stopped)
		}

		_ = s.socket.Close()
		s.wg.Wait()
	})
}

func (s *server) runQueryWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-s.queryQueue:
			s.handleQuery(ctx, msg)
		}
	}
}

func (s *server) dispatchIncoming(ctx context.Context, recvMsg dht.RecvMsg) {
	switch recvMsg.Msg.Y {
	case dht.YQuery:
		if s.queryQueue != nil {
			// Drop excess incoming queries non-blockingly under flood conditions.
			select {
			case s.queryQueue <- recvMsg:
			default:
			}
		} else {
			s.handleQuery(ctx, recvMsg)
		}
	case dht.YResponse, dht.YError:
		s.handleResponse(recvMsg)
	}
}

func (s *server) read(ctx context.Context) {
	/*   The field size sets a theoretical limit of 65,535 bytes (8 byte header + 65,527 bytes of
	 * data) for a UDP datagram. However the actual limit for the data length, which is imposed by
	 * the underlying IPv4 protocol, is 65,507 bytes (65,535 − 8 byte UDP header − 20 byte IP
	 * header).
	 *
	 *   In IPv6 jumbograms it is possible to have UDP packets of size greater than 65,535 bytes.
	 * RFC 2675 specifies that the length field is set to zero if the length of the UDP header plus
	 * UDP data is greater than 65,535.
	 *
	 * https://en.wikipedia.org/wiki/User_Datagram_Protocol
	 */
	buffer := make([]byte, 65507)

	for {
		if ctx.Err() != nil {
			return
		}

		n, from, err := s.socket.Receive(buffer)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}

			s.logger.Debugw("socket read error", "error", err)

			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Millisecond):
				continue
			}
		}

		if n == 0 {
			/* Datagram sockets in various domains  (e.g., the UNIX and Internet domains) permit
			 * zero-length datagrams. When such a datagram is received, the return value (n) is 0.
			 */
			continue
		}

		var msg dht.Msg

		err = bencode.Unmarshal(buffer[:n], &msg)
		if err != nil {
			s.logger.Debugw("could not unmarshal packet data", "error", err)
			continue
		}

		recvMsg := dht.RecvMsg{
			Msg:  msg,
			From: canonicalAddrPort(from),
		}

		s.dispatchIncoming(ctx, recvMsg)
	}
}

func (s *server) handleQuery(ctx context.Context, msg dht.RecvMsg) {
	ctx, cancel := context.WithTimeout(ctx, s.responderTimeout)
	defer cancel()

	res := dht.Msg{
		T: msg.Msg.T,
		Y: dht.YResponse,
	}

	ret, retErr := s.responder.Respond(ctx, msg)
	if retErr != nil {
		if errors.Is(retErr, responder.ErrTooManyRequests) {
			return
		}

		res.Y = dht.YError

		var dhtErr *dht.Error
		if errors.As(retErr, &dhtErr) {
			res.E = dhtErr
		} else {
			var dhtErrVal dht.Error
			if errors.As(retErr, &dhtErrVal) {
				res.E = &dhtErrVal
			} else {
				res.E = &dht.Error{
					Code: dht.ErrorCodeServerError,
					Msg:  "server error",
				}

				s.logger.Errorw("server error", "msg", msg, "retErr", retErr)
			}
		}
	} else {
		res.R = &ret
	}

	if sendErr := s.send(msg.From, res); sendErr != nil {
		s.logger.Debugw("could not send response", "msg", msg, "retErr", sendErr)
	}
}

func (s *server) handleResponse(msg dht.RecvMsg) {
	key := queryKey{
		addr:          canonicalAddrPort(msg.From),
		transactionID: msg.Msg.T,
	}

	s.mutex.Lock()

	ch, ok := s.queries[key]
	if ok {
		delete(s.queries, key)
	}

	s.mutex.Unlock()

	if ok {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (s *server) Query(
	ctx context.Context,
	addr netip.AddrPort,
	q string,
	args dht.MsgArgs,
) (r dht.RecvMsg, err error) {
	canonicalAddr := canonicalAddrPort(addr)
	transactionID := s.idIssuer.Issue()
	key := queryKey{
		addr:          canonicalAddr,
		transactionID: transactionID,
	}
	ch := make(chan dht.RecvMsg, 1)

	delivered := false

	s.mutex.Lock()
	s.queries[key] = ch
	s.mutex.Unlock()

	defer (func() {
		if delivered {
			return
		}

		s.mutex.Lock()
		delete(s.queries, key)
		s.mutex.Unlock()
	})()

	msg := dht.Msg{
		Q: q,
		T: transactionID,
		A: &args,
		Y: dht.YQuery,
	}
	if sendErr := s.send(canonicalAddr, msg); sendErr != nil {
		s.logger.Debugw("could not send query", "msg", msg, "sendErr", sendErr)
		err = sendErr

		return
	}

	queryCtx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	select {
	case <-queryCtx.Done():
		err = queryCtx.Err()
		return
	case res, ok := <-ch:
		if !ok {
			err = errors.New("channel closed")
			return
		}

		delivered = true
		r = res

		if res.Msg.Y == dht.YError {
			if res.Msg.E == nil {
				err = errors.New("error missing from response")
			} else {
				err = res.Msg.E
			}
		} else if r.Msg.R == nil {
			err = errors.New("return data missing from response")
		}

		return
	}
}

func (s *server) send(addr netip.AddrPort, msg dht.Msg) error {
	data, encodeErr := bencode.Marshal(msg)
	if encodeErr != nil {
		return encodeErr
	}

	sendErr := s.socket.Send(addr, data)
	if sendErr != nil {
		return sendErr
	}

	return nil
}
