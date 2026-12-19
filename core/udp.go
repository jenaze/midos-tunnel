package main

// UDP over the tunnel.
//
// Some networks let only TCP leave (an Iranian data centre that drops outbound
// UDP, ESP and GRE to foreign addresses is the case this was written for), so a
// UDP service - WireGuard, OpenVPN over UDP - can only cross inside the same TLS
// session the TCP ports use.
//
// Each UDP flow (one client address on one relayed port) becomes one stream:
//
//	stream header   0x0000 | 2-byte port      (port 0 never names a TCP stream,
//	                                           so an older server simply refuses)
//	then frames     2-byte length | datagram   in both directions
//
// Datagram boundaries survive because every datagram is framed; ordering is
// whatever TCP gives, which UDP applications already tolerate. A flow that is
// quiet for udpIdle in both directions is closed on both ends.

import (
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

const (
	udpIdle     = 3 * time.Minute
	maxDatagram = 65535
)

var errDatagramTooLarge = errors.New("datagram larger than 65535 bytes")

// writeUDPHeader opens a UDP stream: the reserved port 0, then the real port.
func writeUDPHeader(w io.Writer, port uint16) error {
	var b [4]byte
	binary.BigEndian.PutUint16(b[2:], port)
	_, err := w.Write(b[:])
	return err
}

// writeFrame sends one datagram as a single write, so it is never interleaved
// with another writer's bytes.
var frameBuffers = sync.Pool{New: func() any { return new([2048]byte) }}

func writeFrame(w io.Writer, p []byte) error {
	if len(p) > maxDatagram {
		return errDatagramTooLarge
	}
	var buf []byte
	if len(p) <= 2046 {
		b := frameBuffers.Get().(*[2048]byte)
		defer frameBuffers.Put(b)
		buf = b[:2+len(p)]
	} else {
		buf = make([]byte,2+len(p))
	}
	binary.BigEndian.PutUint16(buf, uint16(len(p)))
	copy(buf[2:], p)
	_, err := w.Write(buf)
	return err
}

// readFrame reads one datagram into buf and returns its length.
func readFrame(r io.Reader, buf []byte) (int, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, err
	}
	n := int(binary.BigEndian.Uint16(h[:]))
	if n > len(buf) {
		return 0, errDatagramTooLarge
	}
	_, err := io.ReadFull(r, buf[:n])
	return n, err
}

// ---------------------------------------------------------------------------
// client side (Iran): listen on UDP, one stream per client address
// ---------------------------------------------------------------------------

// udpQueue is how many datagrams a flow holds while its stream is being opened
// or its carrier is slow; beyond that datagrams are dropped, as UDP would.
const udpQueue = 256

type udpFlow struct {
	out    chan *[]byte
	queued atomic.Int64
	last atomic.Int64 // unix nanoseconds of the last datagram either way

	closeOnce sync.Once
	done      chan struct{}
	mu        sync.Mutex
	st        net.Conn // nil until the stream is open
}

func newUDPFlow() *udpFlow {
	f := &udpFlow{out: make(chan *[]byte, udpQueue), done: make(chan struct{})}
	f.touch()
	return f
}

// Limit retained payload even for nearly 64 KiB datagrams. Each flow has one producer.
const udpQueueBytes = 512 << 10

// Reuse typical network-sized buffers. Do not retain oversized datagrams.
var udpBuffers = sync.Pool{New: func() any { b := make([]byte, 1536); return &b }}

func releaseUDP(p *[]byte) {
	if cap(*p) == 1536 {
		udpBuffers.Put(p)
	}
}

func (f *udpFlow) enqueue(data []byte) bool {
	size := int64(len(data))
	if len(f.out) == cap(f.out) || f.queued.Load()+size > udpQueueBytes {
		return false
	}
	var p *[]byte
	if len(data) <= 1536 {
		p = udpBuffers.Get().(*[]byte)
		*p = (*p)[:len(data)]
	} else {
		b := make([]byte, len(data))
		p = &b
	}
	copy(*p, data)
	f.queued.Add(size)
	select {
	case f.out <- p:
		return true
	case <-f.done:
		releaseUDP(p)
		f.queued.Add(-size)
		return false
	}
}

func (f *udpFlow) touch() { f.last.Store(time.Now().UnixNano()) }

func (f *udpFlow) idle(now time.Time) bool {
	return now.Sub(time.Unix(0, f.last.Load())) > udpIdle
}

func (f *udpFlow) close() {
	f.closeOnce.Do(func() {
		close(f.done)
		f.mu.Lock()
		if f.st != nil {
			_ = f.st.Close()
		}
		f.mu.Unlock()
	})
}

// run opens the flow's stream and pumps datagrams both ways. It runs in its
// own goroutine, so a carrier that cannot connect stalls only this flow and
// never the socket's read loop (which would starve every other client).
func (f *udpFlow) run(pool *carrierPool, m portMap, pc *net.UDPConn, addr netip.AddrPort) {
	defer f.close()
	st, err := pool.stream()
	if err != nil {
		log.Printf("no carrier for udp :%d: %v", m.remote, err)
		return
	}
	f.mu.Lock()
	select {
	case <-f.done: // dropped while the stream was being opened
		f.mu.Unlock()
		_ = st.Close()
		return
	default:
	}
	f.st = st
	f.mu.Unlock()
	if writeUDPHeader(st, m.remote) != nil {
		return
	}
	ctr := stats.port("udp", m.remote)
	ctr.total.Add(1)
	ctr.active.Add(1)
	defer ctr.active.Add(-1)

	go func() {
		defer f.close()
		in := make([]byte, maxDatagram)
		for {
			k, err := readFrame(st, in)
			if err != nil {
				return
			}
			f.touch()
			if _, err := pc.WriteToUDPAddrPort(in[:k], addr); err != nil {
				return
			}
			ctr.down.Add(uint64(k))
		}
	}()

	for {
		select {
		case <-f.done:
			return
		case p := <-f.out:
			size := len(*p)
			f.queued.Add(-int64(size))
			_ = st.SetWriteDeadline(time.Now().Add(udpIdle))
			err := writeFrame(st, *p)
			releaseUDP(p)
			if err != nil {
				ctr.dropped.Add(1)
				return
			}
			ctr.up.Add(uint64(size))
		}
	}
}

// Bound per-listener sockets and goroutines. The cap targets
// roughly one eighth of physical memory, subject to floor and cap, for the 64 KiB receive buffers.
var maxUDPFlows = sync.OnceValue(func() int {
	total, _ := readMem()
	if total == 0 {
		return 2048
	}
	return int(min(max(total/(8*65536), 256), 16384))
})

func serveUDPPort(pool *carrierPool, m portMap, pc *net.UDPConn) error {
	flowLimit := maxUDPFlows()
	defer pc.Close()

	var mu sync.Mutex
	ctr := stats.port("udp", m.remote)
	flows := map[netip.AddrPort]*udpFlow{}
	drop := func(key netip.AddrPort, f *udpFlow) {
		mu.Lock()
		if flows[key] == f {
			delete(flows, key)
		}
		mu.Unlock()
		f.close()
		// The map no longer accepts new datagrams for this flow.
		ctr.dropped.Add(uint64(len(f.out)))
		for len(f.out) > 0 {
			releaseUDP(<-f.out)
		}
	}

	// Idle flows are closed so a client that went away does not hold a stream
	// (and a socket on the server) forever.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tick := time.NewTicker(30*time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				mu.Lock()
				left := flows
				flows = make(map[netip.AddrPort]*udpFlow)
				mu.Unlock()
				for _,f := range left {
					f.close()
				}
				return
			case now := <-tick.C:
				var stale []*udpFlow
				mu.Lock()
				for key,f := range flows {
					if f.idle(now) {
						delete(flows,key)
						stale = append(stale,f)
					}
				}
				mu.Unlock()
				for _,f := range stale {
					f.close()
				}
			}
		}
	}()

	buf := make([]byte, maxDatagram)
	for {
		n, addr, err := pc.ReadFromUDPAddrPort(buf)
		if err != nil {
			return err
		}
		key := addr
		mu.Lock()
		f := flows[key]
		if f == nil {
			if len(flows) >= flowLimit {
				mu.Unlock()
				ctr.dropped.Add(1)
				continue
			}
			f = newUDPFlow()
			flows[key] = f
			go func(key netip.AddrPort, f *udpFlow) {
				defer drop(key, f)
				f.run(pool, m, pc, key)
			}(key, f)
		}
		f.touch()
		ok := f.enqueue(buf[:n])
		mu.Unlock()
		if !ok {
			ctr.dropped.Add(1)
		}
	}
}

// ---------------------------------------------------------------------------
// server side (abroad): one UDP socket to the local service per stream
// ---------------------------------------------------------------------------

func handleUDPStream(target string, st net.Conn, port uint16) {
	conn, err := net.Dial("udp", target)
	if err != nil {
		log.Printf("dial udp %s: %v", target, err)
		return
	}
	defer conn.Close()
	ctr := stats.port("udp", port)
	ctr.total.Add(1)
	ctr.active.Add(1)
	defer ctr.active.Add(-1)

	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done); _ = st.Close(); _ = conn.Close() }) }
	defer stop()

	// service -> client
	go func() {
		defer stop()
		buf := make([]byte, maxDatagram)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(udpIdle))
			n, err := conn.Read(buf)
			if err != nil {
				// A read timeout alone is not idleness: traffic may be flowing
				// the other way. Only give up when both directions were quiet.
				if ne, ok := err.(net.Error); ok && ne.Timeout() &&
					time.Since(time.Unix(0, last.Load())) < udpIdle {
					continue
				}
				return
			}
			last.Store(time.Now().UnixNano())
			_ = st.SetWriteDeadline(time.Now().Add(udpIdle))
			if writeFrame(st, buf[:n]) != nil {
				return
			}
			ctr.down.Add(uint64(n))
		}
	}()

	// client -> service
	buf := make([]byte, maxDatagram)
	for {
		n, err := readFrame(st, buf)
		if err != nil {
			return
		}
		last.Store(time.Now().UnixNano())
		if _, err := conn.Write(buf[:n]); err != nil {
			return
		}
		ctr.up.Add(uint64(n))
		select {
		case <-done:
			return
		default:
		}
	}
}
