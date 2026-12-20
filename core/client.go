package main

// The Iran side: the user-facing listeners, and the pool of carriers that their
// connections ride on.

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xtaci/smux"
)

// session is one multiplexed carrier.
type session struct {
	streamMux
	c       *carrier
	rtt     atomic.Int64
	penalty atomic.Int64
}

// carrierPool keeps a few long-lived carriers open and hands out streams.
//
// One carrier per user connection would be both slow (a handshake each time)
// and conspicuous (a burst of identical short-lived connections). A small pool
// of long-lived carriers carrying many multiplexed streams looks far more like
// a browser talking to a website.
//
// When this side dials, the pool owns a fixed number of slots and redials a
// slot whose carrier died. In reverse mode the server opens the carriers, and
// the pool simply uses whichever of them are alive.
type carrierPool struct {
	standby      *carrierPool
	onBackup     atomic.Bool
	preferBackup atomic.Bool
	cfg          *Config
	next         atomic.Uint64

	mu       sync.Mutex
	slots    []*session   // dialing: one per configured carrier
	stop     chan struct{}
	closed   bool
	accepted []*session   // reverse: carriers the server opened towards us
	ready    chan struct{}
}

// reverseWait is how long a user connection waits for the server to open a
// carrier in reverse mode before it is refused.
const reverseWait = 10 * time.Second

func newCarrierPool(cfg *Config) *carrierPool {
	p := &carrierPool{cfg: cfg, stop: make(chan struct{}), ready: make(chan struct{})}
	if cfg.dials() {
		p.slots = make([]*session, cfg.Carriers)
		for idx := range p.slots {
			go p.maintain(idx)
		}
	}
	return p
}

// memTotal is the server's RAM in bytes (0 where it cannot be read); tests
// replace it.
var memTotal = func() uint64 { t, _ := readMem(); return t }

// muxV2RecvBuffer is a carrier's receive cap with mux v2. Every stream has
// its own window there, so the cap no longer has to be small to keep one slow
// stream from starving the others; it only bounds what one carrier may hold
// for many slow users at once. It grows with the server's memory: a sixteenth
// of the RAM (a 1 GB server runs several carriers and tunnels), at most
// 256 MB, and never below four times the preset's v1 cap.
func muxV2RecvBuffer(t tuning) int {
	ram := memTotal()
	if ram == 0 {
		ram = 1 << 30
	}
	return max(int(min(ram/16, 256<<20)), 4*t.recvBuf)
}

func smuxConfig(cfg *Config) *smux.Config {
	t := cfg.tune()
	c := smux.DefaultConfig()
	c.KeepAliveInterval = 20 * time.Second
	c.KeepAliveTimeout = 60 * time.Second
	if cfg.FastKeepAlive {
		c.KeepAliveInterval = 5 * time.Second
		c.KeepAliveTimeout = 15 * time.Second
	}
	c.MaxReceiveBuffer = t.recvBuf
	c.MaxStreamBuffer = t.streamBuf
	if cfg.MuxVersion == 2 {
		c.Version = 2
		c.MaxReceiveBuffer = muxV2RecvBuffer(t)
	}
	return c
}

// stream returns a multiplexed stream on a live carrier.
func (p *carrierPool) stream() (net.Conn, error) {
	if p.standby != nil {
		return p.preferredStream()
	}
	if !p.cfg.dials() {
		return p.acceptedStream()
	}
	start := int(p.next.Add(1) % uint64(len(p.slots)))
	deadline := time.Now().Add(dialTimeout)
	for {
		p.mu.Lock()
		ready := p.ready
		p.mu.Unlock()
		if st := p.bestReady(start); st != nil {
			return st, nil
		}
		wait := time.Until(deadline)
		if wait <= 0 {
			return nil, errors.New("no ready carrier")
		}
		select {
		case <-p.stop:
			return nil, net.ErrClosed
		case <-ready:
		case <-time.After(wait):
			return nil, errors.New("no ready carrier")
		}
	}
}

// tryOpen opens a stream on the slot's carrier if it is alive.
func (p *carrierPool) tryOpen(idx int) net.Conn {
	p.mu.Lock()
	s := p.slots[idx]
	p.mu.Unlock()
	if s == nil || s.IsClosed() {
		return nil
	}
	st, err := s.OpenStream()
	if err != nil {
		// A native connection can be at its stream limit and still healthy.
		if _, native := s.streamMux.(*nativeMux); !native {
			_ = s.Close()
		}
		return nil
	}
	return st
}

// newSession puts the multiplexer on an authenticated carrier this side uses
// to open streams.
func newSession(cfg *Config, c *carrier) (*session, error) {
	ns, err := carrierMux(c, cfg, true)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	c.standby = cfg.standbyPath
	stats.addCarrier(c)
	s := &session{streamMux: ns, c: c}
	go func() {
		defer stats.removeCarrier(c)
		var last uint64
		var measured bool
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ns.CloseChan():
				return
			case <-ticker.C:
				link := c.link()
				if !link.known || link.RTTms <= 0 {
					s.rtt.Store(0)
					continue
				}
				s.rtt.Store(max(1, int64(link.RTTms+0.5)))
				// Penalize new retransmissions, not a lifetime total.
				ms := min(int64(link.RTTms+link.RTTVar), 1000)
				if measured && link.Retrans > last {
					ms += int64(min(link.Retrans-last, 20)) * 10
				}
				last, measured = link.Retrans, true
				s.penalty.Store((3*s.penalty.Load() + ms + 2) / 4)
			}
		}
	}()
	return s, nil
}

func (p *carrierPool) addAccepted(s *session) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		_ = s.Close()
		return
	}
	p.accepted = append(p.accepted, s)
	go func() {
		<-s.CloseChan()
		p.mu.Lock()
		defer p.mu.Unlock()
		for i, old := range p.accepted {
			if old == s {
				p.accepted[i] = p.accepted[len(p.accepted)-1]
				p.accepted[len(p.accepted)-1] = nil
				p.accepted = p.accepted[:len(p.accepted)-1]
				break
			}
		}
	}()
	close(p.ready)
	p.ready = make(chan struct{})
	p.mu.Unlock()
}

func (p *carrierPool) acceptedStream() (net.Conn, error) {
	return p.acceptedUntil(time.Now().Add(reverseWait))
}

func (p *carrierPool) acceptedUntil(deadline time.Time) (net.Conn, error) {
	for {
		p.mu.Lock()
		live := p.accepted[:0]
		for _, s := range p.accepted {
			if !s.IsClosed() {
				live = append(live, s)
			}
		}
		clear(p.accepted[len(live):])
		p.accepted = live
		ready := p.ready
		var s *session
		if len(live) > 0 {
			start := int(p.next.Add(1)%uint64(len(live)))
			s = live[start]
			best := s.loadScore()
			for i := 1; i < len(live); i++ {
				candidate := live[(start+i)%len(live)]
				if score := candidate.loadScore(); score < best {
					s, best = candidate, score
				}
			}
		}
		p.mu.Unlock()

		if s != nil {
			if st, err := s.OpenStream(); err == nil {
				return st, nil
			}
			if _, native := s.streamMux.(*nativeMux); native {
				return nil, errors.New("QUIC stream unavailable")
			}
			_ = s.Close()
			continue
		}
		wait := time.Until(deadline)
		if wait <= 0 {
			return nil, errors.New("no carrier from the server")
		}
		select {
		case <-ready:
		case <-p.stop:
			return nil, net.ErrClosed
		case <-time.After(wait):
		}
	}
}

// One owner per slot. Users share the first ready path, including during
// recovery. A broken slot is replenished even when its siblings remain healthy.
func (p *carrierPool) maintain(idx int) {
	backoff := time.Second
	var current *session
	for {
		select {
		case <-p.stop:
			return
		default:
		}
		c, err := dialSlot(p.cfg, idx)
		var fresh *session
		if err == nil {
			fresh, err = newSession(p.cfg, c)
		}
		if err != nil {
			stats.setError(err)
			select {
			case <-p.stop:
				return
			case <-time.After(backoff + time.Duration(rand.Int63n(int64(backoff/2)))):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			_ = fresh.Close()
			return
		}
		old := current
		current = fresh
		p.slots[idx] = fresh
		close(p.ready)
		p.ready = make(chan struct{})
		p.mu.Unlock()
		if old != nil && !old.IsClosed() {
			go drainSession(old, p.stop)
		}
		backoff = time.Second
		var rotate <-chan time.Time
		if p.cfg.RotateSec > 0 {
			rotate = time.After(time.Duration(float64(time.Second)*float64(p.cfg.RotateSec)*(0.7+0.6*rand.Float64())))
		}
		start := time.Now()
		select {
		case <-p.stop:
			return
		case <-current.CloseChan():
			if time.Since(start) < time.Second {
				select {
				case <-p.stop:
					return
				case <-time.After(time.Second):
				}
			}
		case <-rotate:
		}
	}
}

func (p *carrierPool) closeAll() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	close(p.stop)
	all := append(p.accepted, p.slots...)
	p.accepted = nil
	clear(p.slots)
	p.mu.Unlock()
	for _, s := range all {
		if s != nil {
			_ = s.Close()
		}
	}
}

func runClient(cfg *Config) error {
	if err := cfg.normalize(); err != nil {
		return err
	}
	maps, err := cfg.parsePorts()
	if err != nil {
		return err
	}
	udpMaps, err := cfg.parseUDPPorts()
	if err != nil {
		return err
	}
	// Reserve the full mapping before opening carriers or starting any relays.
	// An occupied port should not leave a partial service behind.
	tcp := make([]net.Listener, 0, len(maps))
	udp := make([]*net.UDPConn, 0, len(udpMaps))
	defer func() {
		for _, ln := range tcp {
			_ = ln.Close()
		}
		for _, pc := range udp {
			_ = pc.Close()
		}
	}()
	for _, m := range maps {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", m.local))
		if err != nil {
			return fmt.Errorf("listen %d: %w", m.local, err)
		}
		tcp = append(tcp, ln)
	}
	for _, m := range udpMaps {
		pc, err := net.ListenUDP("udp", &net.UDPAddr{Port: int(m.local)})
		if err != nil {
			return fmt.Errorf("listen udp %d: %w", m.local, err)
		}
		udp = append(udp, pc)
	}
	pool := newCarrierPool(cfg)
	defer pool.closeAll()
	if cfg.Standby != nil {
		pool.standby = newCarrierPool(cfg.Standby)
		defer pool.standby.closeAll()
		if cfg.FailoverRTT > 0 {
			go pool.watchQuality()
		}
	}
	go serveStats(cfg, pool)

	errCh := make(chan error, len(maps)+len(udpMaps)+2)
	for _, pool := range []*carrierPool{pool, pool.standby} {
		if pool == nil || pool.cfg.dials() { continue }
		cfg := pool.cfg
		log.Printf("reverse mode: waiting for the server to open carriers")
		go func() {
			errCh <- listenCarriers(cfg, func(c *carrier) {
				if !auth.ok(cfg, c) || !acceptSlot(cfg,c) {
					return
				}
				s, err := newSession(cfg, c)
				if err != nil {
					return
				}
				log.Printf("carrier from %s (%s)", c.ep.Server, c.ep.Transport)
				pool.addAccepted(s)
			})
		}()
	}

	log.Printf("relaying %d TCP and %d UDP ports", len(tcp), len(udp))
	for i, m := range udpMaps {
		go func() { errCh <- serveUDPPort(pool, m, udp[i]) }()
	}
	for i, m := range maps {
		ln := tcp[i]
		go func(ln net.Listener, m portMap) {
			defer ln.Close()
			for {
				c, err := ln.Accept()
				if err != nil {
					errCh <- err
					return
				}
				go serveLocal(cfg, pool, c, m.remote)
			}
		}(ln, m)
	}
	return <-errCh
}

func serveLocal(cfg *Config, pool *carrierPool, local net.Conn, remote uint16) {
	defer local.Close()
	if t, ok := local.(*net.TCPConn); ok {
		_ = t.SetNoDelay(true)
	}
	st, err := pool.openTCP()
	if err != nil {
		log.Printf("no carrier for :%d: %v", remote, err)
		return
	}
	defer st.Close()
	var user net.Addr
	if cfg.ProxyProtocol {
		user = local.RemoteAddr()
	}
	if err := writeTCPOpen(st, remote, user); err != nil {
		return
	}
	pipeCounted(local, st, stats.port("tcp", remote), cfg.stallLimit())
}

// pipe copies in both directions and returns when either side is done.
func pipe(a, b io.ReadWriteCloser) {
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(a, b); done <- struct{}{} }()
	go func() { _, _ = io.Copy(b, a); done <- struct{}{} }()
	<-done
	_ = a.Close()
	_ = b.Close()
}

// Start at a rotating offset so equal loads share new connections.
func (p *carrierPool) bestReady(start int) net.Conn {
	best, count := -1, int(^uint(0)>>1)
	p.mu.Lock()
	for i := range p.slots {
		idx := (start+i)%len(p.slots)
		if s := p.slots[idx]; s != nil && !s.IsClosed() {
			if n := s.loadScore(); n < count {
				best, count = idx, n
			}
		}
	}
	p.mu.Unlock()
	if best < 0 {
		return nil
	}
	if st := p.tryOpen(best); st != nil {
		return st
	}
	for i := range p.slots {
		if i != best {
			if st := p.tryOpen(i); st != nil {
				return st
			}
		}
	}
	return nil
}

func (s *session) loadScore() int {
	return 20*s.NumStreams() + int(s.penalty.Load())
}

func drainSession(old *session, stop <-chan struct{}) {
	tick := time.NewTicker(5*time.Second)
	defer tick.Stop()
	defer old.Close()
	for {
		select {
		case <-stop:
			return
		case <-old.CloseChan():
			return
		case <-tick.C:
			if old.NumStreams() == 0 {
				return
			}
		}
	}
}
