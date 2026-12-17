package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestAtomicConcurrentReplace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	var wg sync.WaitGroup
	for i := 1; i <= 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := writeFileAtomic(path, bytes.Repeat([]byte{byte(i)}, 4096), 0600); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	b, err := os.ReadFile(path)
	if err != nil || len(b) != 4096 || !bytes.Equal(b, bytes.Repeat(b[:1], 4096)) {
		t.Fatalf("partial config: %v", err)
	}
}

func TestTunnelRollbackAndFailedDelete(t *testing.T) {
	p := newTestPanel(t)
	p.login(testPassword)
	path := filepath.Join(p.s.config().TunnelsDir, "old.json")
	original := []byte("{\"mode\":\"client\",\"extra\":true}\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	restarts := 0
	p.s.run = func(ctx context.Context, cmd string, args ...string) ([]byte, error) {
		if cmd == "systemctl" && len(args) > 0 {
			switch args[0] {
			case "restart":
				restarts++
				if restarts == 1 {
					return nil, errors.New("failed restart")
				}
			case "disable":
				return nil, errors.New("stop failed")
			}
		}
		return p.sys.run(ctx, cmd, args...)
	}
	rec, ok := p.s.tunnelByID("old")
	if !ok || p.s.replaceTunnel(rec, &Config{Name:"new"}) == nil || restarts != 2 {
		t.Fatalf("rollback: found=%t restarts=%d", ok, restarts)
	}
	if w := p.do("DELETE", "/api/tunnels/old", nil, true); w.Code != 500 {
		t.Fatalf("delete: %d", w.Code)
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, original) {
		t.Fatalf("lost original config: %v", err)
	}
}

func TestNoEmptyRelayOrStatsOverlap(t *testing.T) {
	c := &Config{Mode: "client", UDPPorts: []string{" "}}
	if _, err := c.parsePorts(); err == nil {
		t.Fatal("empty UDP-only configuration accepted")
	}
	c.Ports = []string{"39100-39105"}
	p := newTestPanel(t)
	addr := p.s.freeStatsAddr(c)
	if addr == "" {
		t.Fatal("could not assign stats port")
	}
	for i := 39100; i <= 39105; i++ {
		if addr == fmt.Sprintf("127.0.0.1:%d", i) {
			t.Fatal("stats bound a forwarded port")
		}
	}
}

func TestStoppedPoolUnblocksWaiters(t *testing.T) {
	p := newCarrierPool(&Config{Mode:"client", Reverse:true})
	done := make(chan error, 16)
	for range cap(done) {
		go func(){ _,err := p.stream(); done <- err }()
	}
	p.closeAll()
	p.closeAll()
	deadline := time.After(2*time.Second)
	for range cap(done) {
		select {
		case err := <-done:
			if !errors.Is(err, net.ErrClosed) { t.Fatal(err) }
		case <-deadline:
			t.Fatal("waiters stuck during shutdown")
		}
	}
}

func TestReplenishLostSlot(t *testing.T) {
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	srv := &Config{Mode:"server", TCPListen:addr, PSK:testPSK, Ports:[]string{"65535"}}
	go func(){ _ = runServer(srv) }()
	cfg := &Config{Mode:"client", Carriers:2, PSK:testPSK, Endpoints:[]Endpoint{{"tcp",addr}}}
	if err := cfg.normalize(); err != nil { t.Fatal(err) }
	p := newCarrierPool(cfg)
	defer p.closeAll()
	wait := func(old *session) *session {
		deadline := time.Now().Add(10*time.Second)
		for time.Now().Before(deadline) {
			p.mu.Lock()
			a,b := p.slots[0],p.slots[1]
			p.mu.Unlock()
			if a != nil && a != old && b != nil && !a.IsClosed() && !b.IsClosed() {
				return a
			}
			time.Sleep(25*time.Millisecond)
		}
		t.Fatal("slot was never restored")
		return nil
	}
	old := wait(nil)
	_ = old.Close()
	wait(old)
}

func TestUDPQueueLimits(t *testing.T) {
	f := newUDPFlow()
	defer f.close()
	buf := make([]byte, 32768)
	for range udpQueueBytes/len(buf) {
		if !f.enqueue(buf) {
			t.Fatal("queue full too early")
		}
	}
	if f.enqueue([]byte{1}) {
		t.Fatal("queue exceeded retained byte budget")
	}
	if n := testing.AllocsPerRun(100, func(){ f.enqueue(buf) }); n != 0 {
		t.Fatalf("dropping a packet allocated %v objects", n)
	}
}

func TestFleetPortBatchAndRecovery(t *testing.T) {
	cfg := &Config{Mode: "client", Ports: []string{"45000-65535"}, UDPPorts: []string{"45000"}}
	cmd, err := deployCommand("sample", cfg, []string{"45002/tcp","45000/udp","45000/tcp","45001/tcp","45001/tcp"})
	if err != nil { t.Fatal(err) }
	if !strings.Contains(cmd, "45000-45002/tcp 45000/udp") || !strings.Contains(cmd, "45000-65535; do") || len(cmd)>15000 {
		t.Fatal("port ranges were not compacted")
	}
	if _, err := exec.LookPath("bash"); err != nil { t.Skip("bash unavailable") }
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.json")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil { t.Fatal(err) }
	cmd = strings.ReplaceAll(cmd, "/etc/Midos-tunnel/tunnels", dir)
	cmd = strings.ReplaceAll(cmd, "/etc/systemd/system/midos-tunnel@.service", "/bin/true")
	cmd = strings.ReplaceAll(cmd, remoteBin, "/bin/true")
	cmd = `systemctl() {
  echo "$*" >> calls
  case "$1" in
    restart) return 1 ;;
    is-active) [[ "$3" != midos-veil* ]] ;;
    *) return 0 ;;
  esac
}
ss() { echo "$*" >> calls; }
ufw() { echo "Status: inactive"; }
firewall-cmd() { return 1; }
` + cmd
	c := exec.Command("bash", "-c", cmd)
	c.Dir = dir
	c.Stdin = strings.NewReader("replacement")
	out, err := c.CombinedOutput()
	if err == nil { t.Fatal("expected a failed restart") }
	b, _ := os.ReadFile(path)
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if string(b)!="original" || !strings.Contains(string(calls),"\nstart midos-tunnel@sample\n") || strings.Count(string(calls),"-Hln")!=2 {
		t.Fatalf("restore failed: %s %s %s", b,calls,out)
	}
}

func TestPanelContentRevalidation(t *testing.T) {
	h := panelStatic()
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip;q=0, identity")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	tag := w.Header().Get("ETag")
	if tag == "" || tag == "\""+version+"\"" || w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("unexpected headers %v", w.Header())
	}
	r.Header.Set("If-None-Match", tag)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 304 || w.Body.Len() != 0 { t.Fatal("failed cache validation") }
}

func TestFailedStartupReleasesPorts(t *testing.T) {
	busy, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil { t.Fatal(err) }
	defer busy.Close()
	port := freePort(t)
	c := &Config{Mode:"client", PSK:testPSK, Endpoints:[]Endpoint{{"tcp","127.0.0.1:1"}},
		Ports:[]string{fmt.Sprint(port)}, UDPPorts:[]string{fmt.Sprint(busy.LocalAddr().(*net.UDPAddr).Port)}}
	if err := runClient(c); err == nil || !strings.Contains(err.Error(),"listen udp") {
		t.Fatalf("expected UDP conflict: %v", err)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil { t.Fatal(err) }
	ln.Close()
}
