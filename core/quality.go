package main

import (
	"sort"
	"time"
)

// A snapshot represents the selected pool, not the fastest carrier or
// a time series. Do not mix idle standby measurements with primary traffic.
func (t *nodeTunnel) record(d statsDoc) {
	t.Sampled = true
	t.Carriers = len(d.Carriers)
	t.Bytes = bytesFromStats(&d)
	t.OnBackup = d.OnBackup
	for _, p := range d.Ports {
		t.Drops += p.Dropped
	}
	for _, c := range d.Carriers {
		if c.Standby {
			t.Standby++
		}
	}
	backup := t.Standby > 0 && (t.OnBackup || t.Standby == t.Carriers)
	var samples []float64
	for _, c := range d.Carriers {
		if c.Standby != backup {
			continue
		}
		if c.Path > 0 && c.Path <= maxPaths {
			if t.Paths == nil {
				t.Paths = map[int]float64{}
			}
			t.Paths[c.Path] = c.RTTms
		}
		switch c.Transport {
		case "quic":
			t.QUICLost += c.Retrans
			t.QUICSent += c.Sent
		case "tls", "tcp", "grpc", "ws", "stealth", "ssh":
			t.TCPRetrans += c.Retrans
		}
		if c.RTTms > 0 {
			t.Variation += c.RTTVar
			samples = append(samples, c.RTTms)
			t.RTT += c.RTTms
		}
	}
	if n := len(samples); n > 0 {
		sort.Float64s(samples)
		t.RTT /= float64(n)
		t.Variation /= float64(n)
		t.MinRTT, t.MaxRTT = samples[0], samples[n-1]
		t.Median = (samples[(n-1)/2] + samples[n/2]) / 2
		t.P95 = samples[(95*n-1)/100]
		t.RTTs = samples
	}
}

// Use two thresholds to avoid switching on small oscillations. Only route
// new streams over a demonstrably better, measured standby.
type qualityGate struct {
	bad, good int
	backup    bool
	changed   time.Time
}

func (g *qualityGate) update(now time.Time, primary, spare, limit int64) bool {
	if primary <= 0 || spare <= 0 || limit <= 0 {
		*g = qualityGate{}
		return false
	}
	if primary > limit && 5*spare <= 4*primary {
		g.bad++
		g.good = 0
	} else if primary*5 <= limit*4 || spare >= primary {
		g.good++
		g.bad = 0
	} else {
		g.bad, g.good = 0, 0
	}
	if (!g.backup && g.bad >= 3) || (g.backup && g.good >= 6 && now.Sub(g.changed) >= 30*time.Second) {
		g.backup = !g.backup
		g.changed = now
		g.bad, g.good = 0, 0
	}
	return g.backup
}

func (p *carrierPool) bestRTT() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.slots
	if !p.cfg.dials() {
		list = p.accepted
	}
	var best int64
	for _, s := range list {
		if s == nil || s.IsClosed() {
			continue
		}
		if r := s.rtt.Load(); r > 0 && (best == 0 || r < best) {
			best = r
		}
	}
	return best
}

func (p *carrierPool) watchQuality() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var g qualityGate
	for {
		select {
		case <-p.stop:
			return
		case now := <-tick.C:
			p.preferBackup.Store(g.update(now, p.bestRTT(), p.standby.bestRTT(), int64(p.cfg.FailoverRTT)))
		}
	}
}

// Keep a bounded, in-memory history per tunnel. Each snapshot owns its slice:
// HTTP readers can retain older samples while a new poll is being assembled.
type qualityPoint struct {
	At        int64   `json:"at"`
	RTT       float64 `json:"rtt"`
	Variation float64 `json:"variation"`
}

func appendQuality(st *nodeStats, prev *rawSample, cur *rawSample) {
	cur.history = make(map[string][]qualityPoint)
	for i := range st.Tunnels {
		t := &st.Tunnels[i]
		if !t.Sampled || t.RTT <= 0 {
			continue
		}
		var prior []qualityPoint
		if prev != nil && cur.at.Sub(prev.at) < 2*time.Minute {
			prior = prev.history[t.Name]
		}
		if len(prior) >= 60 {
			prior = prior[len(prior)-59:]
		}
		t.History = append(append([]qualityPoint(nil), prior...), qualityPoint{st.At, t.RTT, t.Variation})
		cur.history[t.Name] = t.History
	}
}
