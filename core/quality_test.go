package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestFleetQualitySample(t *testing.T) {
	const raw = `tun pair active {"carriers":[{"transport":"tcp","rtt_ms":30,"retrans":3},{"transport":"quic","rtt_ms":90,"rtt_var_ms":14,"packets_sent":80,"retrans":1},{"standby":true,"rtt_ms":5}],"ports":[{"udp_queue_drops":7}]}`
	now := time.Now()
	st, last := parseStats(raw, nil, now)
	r := st.Tunnels[0]
	if !r.Sampled || r.Carriers != 3 || r.Standby != 1 || r.RTT != 60 || r.P95 != 90 || r.Median != 60 || r.MinRTT != 30 || r.Variation != 7 || r.Drops != 7 || r.QUICSent != 80 || r.QUICLost != 1 || r.TCPRetrans != 3 {
		t.Fatalf("%+v", r)
	}
	for i := 1; i < 72; i++ {
		st, last = parseStats(raw, &last, now.Add(time.Duration(i)*time.Second))
	}
	if len(st.Tunnels[0].History) != 60 || len(r.History) != 1 {
		t.Fatal("unbounded or mutable samples")
	}
	st, _ = parseStats(`tun pair active {"on_backup":true,"carriers":[{"rtt_ms":350},{"standby":true,"rtt_ms":55}]}
tun other active`, &last, now.Add(75*time.Second))
	if st.Tunnels[0].RTT != 55 || st.Tunnels[1].Sampled {
		t.Fatal(st.Tunnels)
	}
}

func TestStatsAddressTopLevel(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	f := filepath.Join(t.TempDir(), "pair.json")
	for _, body := range []string{`{"stats_listen":"127.0.0.1:38003","standby":{"stats_listen":""}}`, `{
  "standby": {
    "stats_listen": ""
  },
  "stats_listen": "127.0.0.1:38003"
}`} {
		if err := os.WriteFile(f, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("sh", "-c", "f=$1\n"+statsAddressScript, "sh", f).Output()
		if err != nil || string(out) != "127.0.0.1:38003\n" {
			t.Fatalf("%q %v", out, err)
		}
	}
}

func TestQualityGate(t *testing.T) {
	var g qualityGate
	now := time.Now()
	check := func(ms, spare int64, expected bool) {
		now = now.Add(2 * time.Second)
		if g.update(now, ms, spare, 150) != expected {
			t.Fatalf("%+v", g)
		}
	}
	check(200, 190, false)
	check(200, 80, false)
	check(200, 80, false)
	check(200, 80, true)
	for range 14 {
		check(90, 80, true)
	}
	check(90, 80, false)
	check(500, 0, false)
}

func TestQualityBothEnds(t *testing.T) {
	l := topoLink{Kind: "direct", Transport: "ws", Port: 443, Reverse: true, Ports: "22222:22222", KCPControl: true, KCPMTU: 1200}
	a, b, _, _, err := fleetDirectConfigs(l, "fl-quality", "192.0.2.1", "192.0.2.2")
	if err != nil {
		t.Fatal(err)
	}
	if b.Endpoints[0].Transport != "ws" || b.WSPath == "" || a.WSPath != b.WSPath {
		t.Fatal("lost reverse WS transport")
	}
	if !a.KCPControl || !b.KCPControl || b.KCPMTU != 1200 {
		t.Fatal("lost KCP tuning")
	}
	l.KCPMTU = 400
	if _, _, _, _, err = fleetDirectConfigs(l, "fl-quality", "192.0.2.1", "192.0.2.2"); err == nil {
		t.Fatal("bad MTU")
	}
}

func TestReliablePortFirst(t *testing.T) {
	r := recommendProbe([]benchProbe{{Reachable: true, Port: 1, LossPct: 80, AvgMs: 1}, {Reachable: true, Port: 2, AvgMs: 100}})
	if r["port"] != 2 || r["order"].([]int)[0] != 1 {
		t.Fatal(r)
	}
}
