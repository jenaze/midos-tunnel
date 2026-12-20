package main

import (
	"github.com/xtaci/smux"
	"net"
	"testing"
	"time"
)

func TestFleetStandby(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		l := topoLink{ID: "link", Kind: "direct", A: "ir", B: "de", Tunnel: "fl-ir-de-abc", Ports: "18080:8080", UDPPorts: "18081:8081", Transport: "tls", Port: 24443, Reverse: reverse, Fallback: &fallbackRoute{Transport: "quic", Port: 24444, Node: "nl"}}
		topo := topology{SelfRole: "none", Nodes: []topoNode{{ID: "ir", Kind: "iran"}, {ID: "de", Kind: "kharej"}, {ID: "nl", Kind: "kharej"}}, Links: []topoLink{l}}
		if err := checkTopology(&topo); err != nil {
			t.Fatal(err)
		}
		ic, primary, _, _, err := fleetDirectConfigs(l, l.Tunnel, "192.0.2.1", "192.0.2.2")
		if err != nil {
			t.Fatal(err)
		}
		b, extra, open, err := attachStandby(l, ic, "192.0.2.1", "192.0.2.3")
		if err != nil {
			t.Fatal(err)
		}
		if b.Name != l.backupName() || b.PSK == primary.PSK || b.PSK != ic.Standby.PSK || b.Ports[0] != "8080" || b.UDPPorts[0] != "8081" {
			t.Fatal("incorrect standby settings")
		}
		if _, err := validated(ic); err != nil {
			t.Fatal(err)
		}
		if reverse {
			if len(extra) != 1 || extra[0] != "24444/udp" || b.Endpoints[0].Server != "192.0.2.1:24444" {
				t.Fatal("reverse listener")
			}
		} else if len(open) != 1 || open[0] != "24444/udp" || ic.Standby.Endpoints[0].Server != "192.0.2.3:24444" {
			t.Fatal("direct listener")
		}
		l.Fallback.Node = "ir"
		if checkTopology(&topo) == nil {
			t.Fatal("Iran as standby")
		}
		l.Fallback.Node = ""
		if err := checkTopology(&topo); err != nil {
			t.Fatal(err)
		}
		l.Fallback.Transport = "tls"
		l.Fallback.Port = 24443
		if checkTopology(&topo) == nil {
			t.Fatal("duplicate socket")
		}
	}
}

func TestWarmStandbySelection(t *testing.T) {
	for _, rev := range []bool{false, true} {
		mk := func() *carrierPool {
			return &carrierPool{cfg: &Config{Mode: "client", Reverse: rev}, slots: make([]*session, 1), stop: make(chan struct{}), ready: make(chan struct{})}
		}
		p, b := mk(), mk()
		p.standby = b
		defer p.closeAll()
		defer b.closeAll()
		connect := func(q *carrierPool) *session {
			a, z := net.Pipe()
			srv, err := smux.Server(z, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { srv.Close() })
			cl, err := smux.Client(a, nil)
			if err != nil {
				t.Fatal(err)
			}
			s := &session{streamMux: smuxAdapter{cl}}
			if rev {
				q.addAccepted(s)
			} else {
				q.slots[0] = s
			}
			return s
		}
		use := func(backup bool) {
			start := time.Now()
			st, err := p.stream()
			if err != nil {
				t.Fatal(err)
			}
			st.Close()
			if p.onBackup.Load() != backup || time.Since(start) > 2*time.Second {
				t.Fatal("incorrect selection or slow standby")
			}
		}
		connect(b)
		s := connect(p)
		use(false)
		s.Close()
		use(true)
		connect(p)
		use(false)
	}
}
