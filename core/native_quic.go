package main

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/xtaci/smux"
)

// Only negotiated peers use native streams. A legacy peer selects h3 and
// continues to carry SMUX on the original authenticated stream.
const nativeALPN = "midos-stream/1"

type streamMux interface {
	OpenStream() (net.Conn, error)
	AcceptStream() (net.Conn, error)
	NumStreams() int
	CloseChan() <-chan struct{}
	IsClosed() bool
	Close() error
	SetDeadline(time.Time) error
}
type smuxAdapter struct{ *smux.Session }

func (m smuxAdapter) OpenStream() (net.Conn, error) {
	st, err := m.Session.OpenStream()
	if err != nil {
		return nil, err
	}
	return st, nil
}
func (m smuxAdapter) AcceptStream() (net.Conn, error) {
	st, err := m.Session.AcceptStream()
	if err != nil {
		return nil, err
	}
	return st, nil
}

// Called only after authenticating the carrier and verifying its bond slot.
func carrierMux(c *carrier, cfg *Config, opener bool) (streamMux, error) {
	if q, ok := c.Conn.(*quicConn); ok && q.conn.ConnectionState().TLS.NegotiatedProtocol == nativeALPN {
		return &nativeMux{q: q}, nil
	}
	makeMux := smux.Server
	if opener {
		makeMux = smux.Client
	}
	s, err := makeMux(c, smuxConfig(cfg))
	if err != nil {
		return nil, err
	}
	return smuxAdapter{s}, nil
}

type nativeMux struct {
	q        *quicConn
	active   atomic.Int64
	deadline atomic.Pointer[time.Time]
}

func (m *nativeMux) Close() error                  { return m.q.Close() }
func (m *nativeMux) NumStreams() int               { return int(m.active.Load()) }
func (m *nativeMux) CloseChan() <-chan struct{}    { return m.q.conn.Context().Done() }
func (m *nativeMux) IsClosed() bool                { return m.q.conn.Context().Err() != nil }
func (m *nativeMux) SetDeadline(t time.Time) error { m.deadline.Store(&t); return nil }
func (m *nativeMux) OpenStream() (net.Conn, error) {
	// Reaching MAX_STREAMS is temporary. Never close unrelated live streams.
	st, err := m.q.conn.OpenStream()
	return m.wrap(st, err)
}
func (m *nativeMux) AcceptStream() (net.Conn, error) {
	ctx := m.q.conn.Context()
	if t := m.deadline.Load(); t != nil && !t.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, *t)
		defer cancel()
	}
	st, err := m.q.conn.AcceptStream(ctx)
	return m.wrap(st, err)
}
func (m *nativeMux) wrap(st *quic.Stream, err error) (net.Conn, error) {
	if err != nil {
		return nil, err
	}
	m.active.Add(1)
	return &nativeStream{Stream: st, m: m}, nil
}

type nativeStream struct {
	*quic.Stream
	m       *nativeMux
	once    sync.Once
	writeMu sync.Mutex
}

func (s *nativeStream) LocalAddr() net.Addr  { return s.m.q.LocalAddr() }
func (s *nativeStream) RemoteAddr() net.Addr { return s.m.q.RemoteAddr() }
func (s *nativeStream) Write(p []byte) (int, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.Stream.Write(p)
}
func (s *nativeStream) CloseWrite() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.Stream.Close()
}
func (s *nativeStream) Close() error {
	s.once.Do(func() {
		s.CancelRead(0)
		// Interrupt a stalled writer before sending FIN.
		_ = s.SetWriteDeadline(time.Now())
		_ = s.CloseWrite()
		s.m.active.Add(-1)
	})
	return nil
}
