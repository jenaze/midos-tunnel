package main

// Live statistics, served as a small JSON document on a loopback address for
// the web panel. Nothing here is sampled or estimated: carrier RTT and
// retransmissions come from the transport itself (the kernel's TCP_INFO, KCP's
// or QUIC's own estimator), and traffic is counted as it is copied.

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type counters struct {
	dropped       atomic.Uint64
	up, down      atomic.Uint64 // bytes towards the service / towards the user
	total, active atomic.Int64  // streams (TCP connections or UDP flows)
}

type tunnelStats struct {
	start time.Time
	good  atomic.Int32 // dialing side: index of the endpoint in use

	mu        sync.Mutex
	carriers  map[*carrier]struct{}
	ports     map[string]*counters
	lastErr   string
	lastErrAt time.Time
}

var stats = &tunnelStats{
	start:    time.Now(),
	carriers: map[*carrier]struct{}{},
	ports:    map[string]*counters{},
}

func (s *tunnelStats) addCarrier(c *carrier) {
	s.mu.Lock()
	s.carriers[c] = struct{}{}
	s.mu.Unlock()
}

func (s *tunnelStats) removeCarrier(c *carrier) {
	s.mu.Lock()
	delete(s.carriers, c)
	s.mu.Unlock()
}

func (s *tunnelStats) port(proto string, port uint16) *counters {
	key := proto + "/" + strconv.Itoa(int(port))
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.ports[key]
	if c == nil {
		c = &counters{}
		s.ports[key] = c
	}
	return c
}

func (s *tunnelStats) setError(err error) {
	s.mu.Lock()
	s.lastErr, s.lastErrAt = err.Error(), time.Now()
	s.mu.Unlock()
}

type carrierDoc struct {
	Standby bool `json:"standby,omitempty"`
	Path int `json:"path,omitempty"`
	Transport string `json:"transport"`
	Peer      string `json:"peer"`
	UpSince   int64  `json:"up_since"`
	linkInfo
	Measured bool `json:"measured"`
}

type portDoc struct {
	Dropped uint64 `json:"udp_queue_drops,omitempty"`
	Proto   string `json:"proto"`
	Port    int    `json:"port"`
	Up      uint64 `json:"bytes_up"`
	Down    uint64 `json:"bytes_down"`
	Streams int64  `json:"streams_total"`
	Active  int64  `json:"streams_active"`
}

type statsDoc struct {
	OnBackup    bool         `json:"on_backup,omitempty"`
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Mode        string       `json:"mode"`
	Reverse     bool         `json:"reverse"`
	UptimeSec   int64        `json:"uptime_s"`
	Endpoint    *Endpoint    `json:"endpoint,omitempty"`
	Endpoints   []Endpoint   `json:"endpoints,omitempty"`
	Carriers    []carrierDoc `json:"carriers"`
	Ports       []portDoc    `json:"ports"`
	LastError   string       `json:"last_error,omitempty"`
	LastErrorAt int64        `json:"last_error_at,omitempty"`
}

func (s *tunnelStats) snapshot(cfg *Config) statsDoc {
	d := statsDoc{
		Name: cfg.Name, Version: version, Mode: cfg.Mode, Reverse: cfg.Reverse,
		UptimeSec: int64(time.Since(s.start).Seconds()),
		Carriers:  []carrierDoc{}, Ports: []portDoc{},
	}
	if cfg.dials() && len(cfg.Endpoints) > 0 {
		ep := cfg.Endpoints[int(s.good.Load())%len(cfg.Endpoints)]
		d.Endpoint, d.Endpoints = &ep, cfg.Endpoints
	}

	s.mu.Lock()
	cs := make([]*carrier, 0, len(s.carriers))
	for c := range s.carriers {
		cs = append(cs, c)
	}
	for key, c := range s.ports {
		proto, num := key[:3], key[4:]
		n, _ := strconv.Atoi(num)
		d.Ports = append(d.Ports, portDoc{Proto: proto, Port: n,
			Dropped: c.dropped.Load(), Up: c.up.Load(), Down: c.down.Load(), Streams: c.total.Load(), Active: c.active.Load()})
	}
	if s.lastErr != "" {
		d.LastError, d.LastErrorAt = s.lastErr, s.lastErrAt.Unix()
	}
	s.mu.Unlock()

	// probing reads socket state, so it runs outside the lock
	for _, c := range cs {
		li := c.link()
		d.Carriers = append(d.Carriers, carrierDoc{Standby:c.standby, Path:c.path, Transport: c.ep.Transport, Peer: c.ep.Server,
			UpSince: c.since.Unix(), linkInfo: li, Measured: li.known})
	}
	sort.Slice(d.Carriers, func(i, j int) bool { return d.Carriers[i].UpSince < d.Carriers[j].UpSince })
	sort.Slice(d.Ports, func(i, j int) bool {
		if d.Ports[i].Port != d.Ports[j].Port {
			return d.Ports[i].Port < d.Ports[j].Port
		}
		return d.Ports[i].Proto < d.Ports[j].Proto
	})
	return d
}

// serveStats runs the status endpoint if one is configured. A failure here is
// logged and otherwise ignored: losing the statistics must never stop relaying.
func serveStats(cfg *Config, pools ...*carrierPool) {
	if cfg.StatsListen == "" {
		return
	}
	mux := http.NewServeMux()
	if len(pools) > 0 {
		mux.HandleFunc("POST /link-test", pools[0].linkTest)
	}
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		d := stats.snapshot(cfg)
		if len(pools) > 0 {
			d.OnBackup = pools[0].onBackup.Load()
		}
		_ = json.NewEncoder(w).Encode(d)
	})
	srv := &http.Server{Addr: cfg.StatsListen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if len(pools) > 0 {
		go func() {
			<-pools[0].stop
			_ = srv.Close()
		}()
	}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("stats endpoint: %v", err)
	}
}

// countWriter adds every byte written through it to n.
type countWriter struct {
	w io.Writer
	n *atomic.Uint64
}

func (c countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n.Add(uint64(n))
	return n, err
}

// pipeCounted is pipe with traffic accounting: user is the side facing the
// user, svc the side facing the service.
func pipeCounted(user, svc io.ReadWriteCloser, c *counters, stall time.Duration) {
	c.total.Add(1)
	c.active.Add(1)
	defer c.active.Add(-1)
	done := make(chan *atomic.Uint64, 2)
	var upProgress, downProgress atomic.Uint64
	copySide := func(dst,src io.ReadWriteCloser, bytes,progress *atomic.Uint64) {
		_, err := io.Copy(stallGuard(countWriter{countWriter{dst,bytes},progress},dst,stall),src)
		half,ok := dst.(interface{ CloseWrite() error })
		// smux.WriteTo may report the peer's FIN as io.EOF.
		if (err == nil || err == io.EOF) && ok && half.CloseWrite() == nil {
			if bytes == &c.up {
				done <- &downProgress
			} else {
				done <- &upProgress
			}
			return
		}
		done <- nil
	}
	go copySide(svc,user,&c.up,&upProgress)
	go copySide(user,svc,&c.down,&downProgress)
	if progress := <-done; progress != nil {
		if stall <= 0 {
			stall = defaultStall
		}
		last := progress.Load()
		tick := time.NewTicker(stall)
		defer tick.Stop()
	wait:
		for {
			select {
			case <-done:
				break wait
			case <-tick.C:
				current := progress.Load()
				if current == last {
					break wait
				}
				last = current
			}
		}
	}
	_ = user.Close()
	_ = svc.Close()
}
