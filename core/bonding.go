package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type BondPath struct {
	Iran string `json:"iran"`
	Abroad string `json:"abroad"`
}

const maxPaths = 8

func (c *Config) normalizeBond() error {
	if c.BondMode == "" { return nil }
	if c.BondMode != "balance" && c.BondMode != "stripe" {
		return errors.New("unknown bond_mode")
	}
	if len(c.BondPaths)<2 || len(c.BondPaths)>maxPaths {
		return errors.New("bonding requires 2 to 8 distinct IPv4 pairs")
	}
	seen := map[BondPath]bool{}
	for _, p := range c.BondPaths {
		for _, addr := range []string{p.Iran,p.Abroad} {
			ip := net.ParseIP(addr).To4()
			if ip == nil || ip.String()!=addr || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
				return errors.New("bonding requires explicit unicast IPv4 addresses")
			}
		}
		if seen[p] { return errors.New("duplicate bonding pair") }
		seen[p] = true
	}
	if c.ICMPListen!="" || c.dials() && (len(c.Endpoints)>1 ||
		len(c.Endpoints)==0 && c.Transport=="icmp" ||
		len(c.Endpoints)==1 && c.Endpoints[0].Transport=="icmp") {
		return errors.New("bonding requires one non-ICMP transport endpoint")
	}
	c.Carriers,c.MuxVersion = len(c.BondPaths),2
	return nil
}

func (c *Config) dialTCP(addr string) (net.Conn,error) {
	d := net.Dialer{Timeout:dialTimeout}
	if c.sourceIP!="" { d.LocalAddr=&net.TCPAddr{IP:net.ParseIP(c.sourceIP)} }
	return d.Dial("tcp",addr)
}

func (c *Config) boundUDP(server string) (*net.UDPConn,*net.UDPAddr,error) {
	addr,err := net.ResolveUDPAddr("udp4",server)
	if err!=nil { return nil,nil,err }
	pc,err := net.ListenUDP("udp4",&net.UDPAddr{IP:net.ParseIP(c.sourceIP)})
	return pc,addr,err
}

// Check the ordered path list before handing an authenticated socket to smux.
func (c *Config) slotHello(n int) [18]byte {
	data,_ := json.Marshal(c.BondPaths)
	sum := sha256.Sum256(append(data, c.BondMode...))
	h := [18]byte{0xb1,byte(n)}
	copy(h[2:],sum[:16])
	return h
}

func dialSlot(cfg *Config, idx int) (*carrier,error) {
	if cfg.BondMode=="" { return dialAuthenticated(cfg,&stats.good) }
	cp := *cfg
	p,ep := cfg.BondPaths[idx],cfg.Endpoints[0]
	_,port,err := net.SplitHostPort(ep.Server)
	if err!=nil { return nil,err }
	src,dst := p.Iran,p.Abroad
	if cfg.Reverse { src,dst=dst,src }
	ep.Server=net.JoinHostPort(dst,port)
	cp.Endpoints,cp.sourceIP=[]Endpoint{ep},src
	c,err := dialAuthenticated(&cp,new(atomic.Int32))
	if err!=nil { return nil,err }
	c.path=idx+1
	h := cfg.slotHello(c.path)
	var ack [18]byte
	c.SetDeadline(time.Now().Add(10*time.Second))
	if _,err=c.Write(h[:]); err==nil { _,err=io.ReadFull(c,ack[:]) }
	if err!=nil || ack!=h {
		c.Close()
		return nil,errors.New("bond handshake failed: check versions, mode and path order")
	}
	c.SetDeadline(time.Time{})
	return c,nil
}

func acceptSlot(cfg *Config,c *carrier) bool {
	if cfg.BondMode=="" { return true }
	c.SetDeadline(time.Now().Add(10*time.Second))
	var h [18]byte
	_,err := io.ReadFull(c,h[:])
	n := int(h[1])
	if err==nil && n>0 && n<=len(cfg.BondPaths) && h==cfg.slotHello(n) {
		if _,err=c.Write(h[:]); err==nil {
			c.path=n
			c.SetDeadline(time.Time{})
			return true
		}
	}
	c.Close()
	return false
}

// During rotation an old and a new session can briefly share a path.
func (p *carrierPool) livePaths() []*session {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.slots
	if !p.cfg.dials() { list=p.accepted }
	var byID [maxPaths+1]*session
	for _,s := range list {
		if s!=nil && !s.IsClosed() && s.c.path>0 { byID[s.c.path]=s }
	}
	var live []*session
	for _,s := range byID {
		if s!=nil { live=append(live,s) }
	}
	return live
}

func (p *carrierPool) openTCP() (net.Conn, error) {
	if p.cfg.BondMode != "" && !p.preferBackup.Load() {
		live := p.livePaths()
		if len(live) > 1 {
			if p.cfg.BondMode == "stripe" {
				if b, err := openBond(live); err == nil {
					return b, nil
				}
				// No application bytes were sent. Retry via a single live stream.
			} else {
				start := int(p.next.Add(1) % uint64(len(live)))
				best := start
				score := live[start].loadScore()
				for i := 1; i < len(live); i++ {
					j := (start + i) % len(live)
					if n := live[j].loadScore(); n < score {
						score, best = n, j
					}
				}
				if st, err := live[best].OpenStream(); err == nil {
					return st, nil
				}
			}
		}
	}
	return p.stream()
}

func openBond(live []*session) (net.Conn,error) {
	if len(live)<2 || len(live)>maxPaths { return nil,errors.New("insufficient active paths") }
	var h [25]byte
	h[6],h[24]=7,byte(len(live))
	if _,err:=rand.Read(h[7:23]); err!=nil { return nil,err }
	var lanes []net.Conn
	for i,s := range live {
		st,err := s.OpenStream()
		if err==nil {
			lanes=append(lanes,st)
			h[23]=byte(i)
			st.SetWriteDeadline(time.Now().Add(10*time.Second))
			_,err=st.Write(h[:])
			st.SetWriteDeadline(time.Time{})
		}
		if err!=nil {
			for _,l:=range lanes { l.Close() }
			return nil,err
		}
	}
	return newBond(lanes),nil
}

type bondKey struct {
	cfg *Config
	id [16]byte
}
type pendingBond struct {
	lanes []net.Conn
	timer *time.Timer
	count int
}
var joinMu sync.Mutex
var pending = make(map[bondKey]*pendingBond)

func joinBond(cfg *Config,st net.Conn,allowed map[uint16]string) {
	var h [18]byte
	if _,err:=io.ReadFull(st,h[:]); err!=nil || cfg.BondMode=="" {
		st.Close()
		return
	}
	i,n:=int(h[16]),int(h[17])
	if i>=n || n<2 || n>len(cfg.BondPaths) { st.Close(); return }
	key:=bondKey{cfg:cfg}
	copy(key.id[:],h[:16])
	joinMu.Lock()
	g:=pending[key]
	if g==nil {
		if len(pending)>=1024 { joinMu.Unlock(); st.Close(); return }
		g=&pendingBond{lanes:make([]net.Conn,n)}
		pending[key]=g
		g.timer=time.AfterFunc(10*time.Second,func(){
			joinMu.Lock()
			if pending[key]!=g { joinMu.Unlock(); return }
			delete(pending,key)
			joinMu.Unlock()
			for _,l:=range g.lanes { if l!=nil { l.Close() } }
		})
	}
	if len(g.lanes)!=n || g.lanes[i]!=nil { joinMu.Unlock(); st.Close(); return }
	g.lanes[i]=st
	g.count++
	if g.count<n { joinMu.Unlock(); return }
	delete(pending,key)
	g.timer.Stop()
	joinMu.Unlock()
	b:=newBond(g.lanes)
	defer b.Close()
	b.SetReadDeadline(time.Now().Add(10*time.Second))
	kind,port,user,err:=readStreamOpen(b)
	if err!=nil { return }
	b.SetReadDeadline(time.Time{})
	switch kind {
	case kindTCP: forwardTCP(cfg,b,allowed,port,user)
	case kindLinkTest: serveLinkTest(b)
	}
}

// Each direction independently rotates after every length-prefixed frame.
// A zero length is an orderly half-close. Losing a lane aborts the stream.
type bondConn struct {
	net.Conn
	lanes []net.Conn
	rmu,wmu sync.Mutex
	ri,wi,left int
	fin,sent bool
	once sync.Once
}

func newBond(lanes []net.Conn) *bondConn {
	return &bondConn{Conn:lanes[0],lanes:lanes}
}

func (b *bondConn) Read(p []byte) (int,error) {
	b.rmu.Lock()
	defer b.rmu.Unlock()
	if len(p)==0 { return 0,nil }
	if b.fin { return 0,io.EOF }
	l:=b.lanes[b.ri]
	if b.left==0 {
		var h [2]byte
		if _,err:=io.ReadFull(l,h[:]); err!=nil {
			if err==io.EOF { err=io.ErrUnexpectedEOF }
			return 0,err
		}
		b.left=int(binary.BigEndian.Uint16(h[:]))
		if b.left==0 { b.fin=true; return 0,io.EOF }
	}
	n,err:=l.Read(p[:min(len(p),b.left)])
	b.left-=n
	if b.left==0 { b.ri=(b.ri+1)%len(b.lanes) }
	if err==io.EOF { err=io.ErrUnexpectedEOF }
	return n,err
}

var frames=sync.Pool{New:func() any { return new([32770]byte) }}

func (b *bondConn) Write(p []byte) (int,error) {
	b.wmu.Lock()
	defer b.wmu.Unlock()
	if b.sent { return 0,net.ErrClosed }
	buf:=frames.Get().(*[32770]byte)
	defer frames.Put(buf)
	total:=0
	for len(p)>0 {
		n:=copy(buf[2:],p)
		binary.BigEndian.PutUint16(buf[:2],uint16(n))
		m,err:=b.lanes[b.wi].Write(buf[:n+2])
		if err!=nil || m!=n+2 {
			b.Close()
			if err==nil { err=io.ErrShortWrite }
			return total,err
		}
		total+=n
		p=p[n:]
		b.wi=(b.wi+1)%len(b.lanes)
	}
	return total,nil
}

func (b *bondConn) CloseWrite() error {
	b.wmu.Lock()
	defer b.wmu.Unlock()
	if b.sent { return nil }
	b.sent=true
	_,err:=b.lanes[b.wi].Write([]byte{0,0})
	return err
}

func (b *bondConn) Close() error {
	b.once.Do(func(){ for _,l:=range b.lanes { l.Close() } })
	return nil
}
func (b *bondConn) SetDeadline(t time.Time) error {
	for _,l:=range b.lanes { if err:=l.SetDeadline(t); err!=nil { return err } }
	return nil
}
func (b *bondConn) SetReadDeadline(t time.Time) error {
	for _,l:=range b.lanes { if err:=l.SetReadDeadline(t); err!=nil { return err } }
	return nil
}
func (b *bondConn) SetWriteDeadline(t time.Time) error {
	for _,l:=range b.lanes { if err:=l.SetWriteDeadline(t); err!=nil { return err } }
	return nil
}

// A wildcard UDP socket can reply using the default route's address instead
// of the destination of the request. Bind each local address exactly once.
func (c *Config) datagramListeners(addr string) []string {
	if addr=="" { return nil }
	host,port,err:=net.SplitHostPort(addr)
	if c.BondMode=="" || err!=nil || (host!="" && !net.ParseIP(host).IsUnspecified()) {
		return []string{addr}
	}
	var out []string
	seen:=map[string]bool{}
	for _,p:=range c.BondPaths {
		ip:=p.Abroad
		if c.Reverse { ip=p.Iran }
		if !seen[ip] {
			out=append(out,net.JoinHostPort(ip,port))
			seen[ip]=true
		}
	}
	return out
}
