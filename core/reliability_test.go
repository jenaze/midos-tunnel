package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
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
