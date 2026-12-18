package main

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestFleetRestartPair(t *testing.T) {
	f := useFakeFleet(t)
	p := newTestPanel(t)
	const path = "/api/fleet/restart"
	req := map[string]any{"id": "link", "tunnel": "demo"}
	if w := p.do("POST", path, req, true); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous restart: %d", w.Code)
	}
	p.login(testPassword)
	ir := addServer(t, p, "iran", "192.0.2.10")
	de := addServer(t, p, "kharej", "192.0.2.20")
	nl := addServer(t, p, "kharej", "192.0.2.30")
	link := topoLink{ID:"link", A:de, B:ir, Tunnel:"demo", Kind:"direct", Ports:"18080:8080",
		Transport:"tls", Port:24443, Fallback:&fallbackRoute{Node:nl, Transport:"quic", Port:24444}}
	if err := p.s.updateTopology(func(top *topology) error {
		top.Links = append(top.Links, link)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := p.s.loadTopology()
	if w := p.do("POST", path, req, false); w.Code == http.StatusOK {
		t.Fatal("missing header")
	}
	if w := p.do("POST", path, map[string]string{"id":"link","tunnel":"other"}, true); w.Code != http.StatusConflict {
		t.Fatal("stale tunnel accepted")
	}
	const cmd = "systemctl restart 'midos-tunnel@demo.service'"
	if w := p.do("POST", path, req, true); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
	for _, ip := range []string{"192.0.2.10","192.0.2.20"} {
		run, input, ok := f.host(ip).ran(cmd)
		if !ok || input != "" || !strings.Contains(run,"is-active") || strings.Contains(run,"deploy") {
			t.Fatalf("restart on %s: %s", ip, run)
		}
	}
	if _, _, ok := f.host("192.0.2.30").ran("demo-fb"); ok {
		t.Fatal("unexpected standby restart")
	}
	f.host("192.0.2.20").fail = cmd
	req["standby"] = true
	w := p.do("POST", path, req, true)
	var body struct{ Results []restartResult }
	if w.Code != http.StatusBadGateway || json.Unmarshal(w.Body.Bytes(), &body) != nil ||
		len(body.Results)!=3 || body.Results[0].OK || !body.Results[1].OK || !body.Results[2].OK {
		t.Fatalf("partial results: %d %s",w.Code,w.Body)
	}
	if _, _, ok := f.host("192.0.2.30").ran("midos-tunnel@demo-fb.service"); !ok {
		t.Fatal("standby not restarted")
	}
	if !reflect.DeepEqual(before,p.s.loadTopology()) { t.Fatal("configuration changed") }
	link.Reverse = true
	targets, err := p.s.restartTargets(before,link,false)
	if err != nil || targets[0].role != "iran" { t.Fatal("reverse listener first",err) }
	link.Kind, link.Tunnel, link.Fallback = "kernel","kernel",nil
	targets, err = p.s.restartTargets(before,link,false)
	if err != nil || len(targets)!=2 || targets[1].unit!="Midos-tunnel.service" { t.Fatal("kernel units",err) }
	for _, name := range []string{"","x;bad"} {
		link.Kind,link.Tunnel="direct",name
		if _,err:=p.s.restartTargets(before,link,false); err==nil { t.Fatal("bad unit accepted") }
	}
}
