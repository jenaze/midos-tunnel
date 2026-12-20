package main

import (
	"errors"
	"fmt"
)

type fallbackRoute struct {
	RTT       int    `json:"rtt_ms,omitempty"`
	Node      string `json:"node"` // empty means the original service host
	Transport string `json:"transport"`
	Port int `json:"port"`
}

func (l topoLink) backupID(t topology) string {
	if l.Fallback == nil { return "" }
	if l.Fallback.Node != "" { return l.Fallback.Node }
	return otherEnd(l,kernelHub(t,l))
}

func (l topoLink) backupName() string { return l.Tunnel + "-fb" }

func checkFallbacks(t topology) error {
	enabled := false
	for _,l := range t.Links { if l.Fallback != nil { enabled=true;break } }
	if !enabled {return nil}
	type socket struct { id, proto string; port int }
	used := map[socket]bool{}
	for _,l := range t.Links {
		if l.Kind != "direct" {
			if l.Fallback != nil { return errors.New("فالبک برای تانل کرنلی فعال نیست") }
			continue
		}
		ir := kernelHub(t,l)
		listener := otherEnd(l,ir)
		if l.Reverse { listener = ir }
		tr := firstNonEmpty(l.Transport,"tls")
		port := l.Port
		if port == 0 { port = defaultCarrierPort[tr] }
		used[socket{listener,carrierProto(tr),port}] = true
		for proto,raw := range map[string]string{"tcp":l.Ports,"udp":l.UDPPorts} {
			maps,_ := parsePortList(splitList(raw))
			for _,m := range maps { used[socket{ir,proto,int(m.local)}] = true }
		}
	}
	for _,l := range t.Links {
		f := l.Fallback
		if f == nil { continue }
		n,ok := nodeByID(t,l.backupID(t))
		if !ok || roleOf(t,n)!="kharej" || f.Node!="" && n.Kind!="kharej" {
			return errors.New("سرور پشتیبان باید یک سرور خارج باشد")
		}
		if f.RTT < 0 || f.RTT > 60000 {
			return errors.New("invalid failover RTT")
		}
		if f.Port < 1 || f.Port > 65535 || !transports[f.Transport] || f.Transport == "icmp" || f.Transport == "ssh" {
			return errors.New("پروتکل یا پورت پشتیبان معتبر نیست")
		}
		host := n.ID
		if l.Reverse { host = kernelHub(t,l) }
		key := socket{host,carrierProto(f.Transport),f.Port}
		if used[key] { return errors.New("پورت پشتیبان تداخل دارد") }
		used[key]=true
	}
	return nil
}

// Build a separate authenticated service on the backup host. The nested
// client runs only a carrier pool, never user listeners or another stats API.
func attachStandby(l topoLink, ic *Config, ir, kh string) (*Config, []string, []string, error) {
	f := l.Fallback
	l.Transport,l.Port,l.Fallback = f.Transport,f.Port,nil
	l.BondMode,l.BondPaths,l.Carriers = "",nil,1
	l.Camouflage,l.Decoy,l.TLSFragment = false,"",false
	b,k,_,open,err := fleetDirectConfigs(l,l.backupName(),ir,kh)
	if err != nil { return nil,nil,nil,err }
	b.StatsListen = ""
	ic.FastKeepAlive, b.FastKeepAlive, k.FastKeepAlive = true,true,true
	if l.Reverse {
		// peerConfig infers TLS from a shared TLS/WS listener.
		k.Endpoints[0].Transport = f.Transport
	}
	ic.FailoverRTT = f.RTT
	ic.Standby = b
	if err := ic.normalize(); err != nil {
		return nil, nil, nil, err
	}
	var extra []string
	if l.Reverse { extra=[]string{fmt.Sprintf("%d/%s",f.Port,carrierProto(f.Transport))} }
	return k,extra,open,nil
}
