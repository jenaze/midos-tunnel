package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"sync/atomic"
	"time"
)

type linkResult struct {
	Streams     int     `json:"streams,omitempty"`
	P95         float64 `json:"p95_ms,omitempty"`
	Jitter      float64 `json:"jitter_ms"`
	UpP95       float64 `json:"up_p95_ms,omitempty"`
	DownP95     float64 `json:"down_p95_ms,omitempty"`
	UpSamples   int     `json:"up_samples,omitempty"`
	DownSamples int     `json:"down_samples,omitempty"`
	Paths       int     `json:"paths,omitempty"`
	RTT         float64 `json:"rtt"`
	Upload      float64 `json:"upload"`
	Download    float64 `json:"download"`
}

var linkBusy atomic.Bool
const samples = 9

func testSize(code byte) int64 {
	switch code {
	case 1:
		return 8 << 20
	case 2:
		return 64 << 20
	case 3:
		return 256 << 20
	}
	return 0
}

func sendSample(w io.Writer, n int64) error {
	var block [32768]byte
	for n > 0 {
		k, err := w.Write(block[:])
		if err != nil {
			return err
		}
		if k != len(block) {
			return io.ErrShortWrite
		}
		n -= int64(k)
	}
	return nil
}

// Only reached on an authenticated carrier. A fixed exchange never dials a destination.
func serveLinkTest(st net.Conn) {
	if !linkBusy.CompareAndSwap(false, true) {
		return
	}
	defer linkBusy.Store(false)
	_ = st.SetDeadline(time.Now().Add(75*time.Second))
	var b [1]byte
	if _, err := io.ReadFull(st, b[:]); err != nil {
		return
	}
	n := testSize(b[0])
	if n == 0 {
		return
	}
	for i := 0; i <= samples; i++ {
		if _, err := io.ReadFull(st, b[:]); err != nil {
			return
		}
		if _, err := st.Write(b[:]); err != nil {
			return
		}
	}
	if _, err := io.CopyN(io.Discard, st, n); err != nil {
		return
	}
	if _, err := st.Write([]byte{1}); err != nil {
		return
	}
	if _, err := io.ReadFull(st, b[:]); err == nil {
		_ = sendSample(st, n)
	}
}

func measureLink(st net.Conn, code byte) (linkResult, error) {
	var result linkResult
	n := testSize(code)
	_ = st.SetDeadline(time.Now().Add(75*time.Second))
	if _, err := st.Write([]byte{0,0,0,0,0,0,0,code}); err != nil {
		return result, err
	}
	var times [samples]time.Duration
	var reply [1]byte
	for i := 0; i <= samples; i++ {
		start := time.Now()
		if _, err := st.Write([]byte{byte(i)}); err != nil {
			return result, err
		}
		if _, err := io.ReadFull(st, reply[:]); err != nil || reply[0] != byte(i) {
			return result, fmt.Errorf("echo failed")
		}
		if i > 0 {
			times[i-1] = time.Since(start)
		}
	}
	sort.Slice(times[:], func(i,j int) bool { return times[i]<times[j] })
	result.RTT = float64(times[samples/2])/1e6
	start := time.Now()
	if err := sendSample(st,n); err != nil {
		return result, err
	}
	if _, err := io.ReadFull(st,reply[:]); err != nil || reply[0] != 1 {
		return result, fmt.Errorf("upload incomplete")
	}
	result.Upload = float64(n)*8/1e6/time.Since(start).Seconds()
	start = time.Now()
	if _, err := st.Write([]byte{1}); err != nil {
		return result, err
	}
	if _, err := io.CopyN(io.Discard,st,n); err != nil {
		return result, err
	}
	result.Download = float64(n)*8/1e6/time.Since(start).Seconds()
	return result,nil
}

func (p *carrierPool) linkTest(w http.ResponseWriter,r *http.Request) {
	code, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil || code < 1 || code > 3 || r.Header.Get("X-Midos-Test") != "1" {
		http.Error(w,"invalid request",400)
		return
	}
	if !linkBusy.CompareAndSwap(false,true) {
		http.Error(w,"busy",409)
		return
	}
	defer linkBusy.Store(false)
	lane,_:=strconv.Atoi(r.URL.Query().Get("lane"))
	var st net.Conn
	paths:=1
	switch {
	case lane == -1 && p.cfg.BondMode == "stripe":
		live := p.livePaths()
		paths = len(live)
		st, err = openBond(live)
	case lane > 0 && p.cfg.BondMode != "":
		for _, s := range p.livePaths() {
			if s.c.path == lane {
				st, err = s.OpenStream()
				break
			}
		}
	case lane==0:
		st,err=p.openTCP()
		if b,ok:=st.(*bondConn); ok { paths=len(b.lanes) }
	}
	if st==nil { err=fmt.Errorf("path unavailable") }
	if err != nil {
		http.Error(w,"no carrier",503)
		return
	}
	defer st.Close()
	stop := context.AfterFunc(r.Context(), func(){ _ = st.Close() })
	defer stop()
	res,err := measureLink(st,byte(code))
	res.Paths=paths
	if err != nil {
		http.Error(w,"test failed",502)
		return
	}
	_ = json.NewEncoder(w).Encode(res)
}

var fleetTestName = regexp.MustCompile("^[a-zA-Z0-9_-]+$")

func (s *panelServer) handleLinkTest(w http.ResponseWriter,r *http.Request) {
	var req struct {
		ID string
		Link string
		Size int
		Lane int
	}
	if readJSON(r,&req) != nil || req.Size < 1 || req.Size > 3 || req.Lane < -1 || req.Lane > maxPaths {
		jsonError(w,400,"invalid test")
		return
	}
	ctx,cancel := context.WithTimeout(r.Context(),95*time.Second)
	defer cancel()
	var result linkResult
	if req.Link != "" {
		top := s.loadTopology()
		for _,l := range top.Links {
			if l.ID != req.Link || l.Kind != "direct" || !fleetTestName.MatchString(l.Tunnel) {
				continue
			}
			n,ok := nodeByID(top,l.A)
			if ok && roleOf(top,n) == "kharej" {
				n,ok = nodeByID(top,l.B)
			}
			if !ok || n.Kind != "iran" || n.State != "ready" {
				break
			}
			cmd := fmt.Sprintf(`f=/etc/Midos-tunnel/tunnels/%s.json
addr=$(`+statsAddressScript+`)
[ -n "$addr" ] && [ "$(echo "$addr" | grep -Ex '127\.0\.0\.1:[0-9]{1,5}')" = "$addr" ] || exit 1
curl -q --noproxy '*' -fsS -m 90 -X POST -H 'X-Midos-Test: 1' "http://$addr/link-test?size=%d&lane=%d"`, l.Tunnel, req.Size, req.Lane)
			out, err := runOut(ctx, fleetExecFor(s, n), cmd)
			if err == nil {
				_ = json.Unmarshal([]byte(out),&result)
			}
			break
		}
	} else if t,ok := s.tunnelByID(req.ID); ok {
		c,err := readTunnelConfig(t.ConfigPath)
		if err == nil && c.Mode == "client" {
			host,port,err := net.SplitHostPort(c.StatsListen)
			num,e := strconv.ParseUint(port,10,16)
			if err == nil && e == nil && net.ParseIP(host).IsLoopback() {
				url := fmt.Sprintf("http://%s/link-test?size=%d&lane=%d",net.JoinHostPort(host,strconv.Itoa(int(num))),req.Size,req.Lane)
				q,err := http.NewRequestWithContext(ctx,"POST",url,nil)
				if err == nil {
					q.Header.Set("X-Midos-Test","1")
					client := http.Client{CheckRedirect: func(*http.Request,[]*http.Request) error {return http.ErrUseLastResponse}}
					if resp,err := client.Do(q); err == nil {
						defer resp.Body.Close()
						if resp.StatusCode == 200 {
							_ = json.NewDecoder(io.LimitReader(resp.Body,4096)).Decode(&result)
						}
					}
				}
			}
		}
	}
	if result.RTT <= 0 || result.Upload <= 0 || result.Download <= 0 {
		jsonError(w,502,"آزمون کامل نشد. نسخه هر دو سمت، فعال بودن آمار و اتصال تونل را بررسی کنید.")
		return
	}
	jsonOK(w,result)
}
