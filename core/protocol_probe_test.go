package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestProbeWorker(t *testing.T) {
	if os.Getenv("MIDOS_TEST_PROBE") == "yes" {
		probeMain()
		os.Exit(0)
	}
}

func TestProbeTransportSuite(t *testing.T) {
	for _, streams := range []int{0, 1, 4} {
		for _, tr := range []string{"tcp", "tls", "ws", "stealth", "grpc", "ssh", "kcp", "quic", "dns", "icmp"} {
			if streams != 4 && tr != "tcp" && tr != "quic" {
				continue
			}
			t.Run(fmt.Sprintf("%s/%d", tr, streams), func(t *testing.T) {
				p := probeSpec{Streams: streams, Protocol: tr, Peer: "127.0.0.1", Secret: randomToken(32), Size: 1, Port: freePort(t), Listen: true}
				if tr == "icmp" {
					pc, e := openRawICMP("0.0.0.0")
					if e != nil {
						t.Skip("no raw socket permission")
					}
					_ = pc.Close()
					p.Port = 0
				}
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				run := func(spec probeSpec, w *probeOutput) error {
					b, _ := json.Marshal(spec)
					cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProbeWorker$")
					cmd.Env = append(os.Environ(), "MIDOS_TEST_PROBE=yes")
					cmd.Stdin = bytes.NewReader(b)
					cmd.Stdout = w
					return cmd.Run()
				}
				ready := make(chan struct{})
				done := make(chan error, 1)
				server := &probeOutput{ready: ready}
				serverSpec := p
				go func() { done <- run(serverSpec, server) }()
				select {
				case <-ready:
				case err := <-done:
					t.Fatalf("server %v %s", err, server.String())
				case <-ctx.Done():
					t.Fatal("server timeout")
				}
				p.Listen = false
				client := &probeOutput{}
				err := run(p, client)
				var r linkResult
				_, data, ok := strings.Cut(client.String(), "PROBE result ")
				if err != nil || !ok || json.Unmarshal([]byte(data), &r) != nil || (streams > 0 && (r.UpP95 <= 0 || r.DownP95 <= 0 || r.P95 <= 0)) || r.Streams != streams || r.RTT <= 0 || r.Download <= 0 || r.Upload <= 0 {
					t.Fatalf("client %v %s", err, client.String())
				}
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			})
		}
	}

}

func TestProbeSpec(t *testing.T) {
	for _, p := range []probeSpec{{Protocol: "tcp", Port: 443, Size: 1, Streams: 1024}, {Protocol: "tcp", Port: 0, Size: 1}, {Protocol: "other", Port: 443, Size: 1}, {Protocol: "icmp", Port: 22, Size: 2}, {Protocol: "quic", Port: 65536, Size: 1}} {
		if p.valid() {
			t.Fatal(fmt.Sprint(p))
		}
	}
	if !(probeSpec{Protocol: "tcp", Port: 65535, Size: 3}).valid() {
		t.Fatal("high port rejected")
	}
}

func TestProbeBusyPort(t *testing.T) {
	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	spec := probeSpec{Protocol: "tcp", Port: ln.Addr().(*net.TCPAddr).Port, Size: 1, Secret: randomToken(32), Listen: true}
	b, _ := json.Marshal(spec)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProbeWorker$")
	cmd.Env = append(os.Environ(), "MIDOS_TEST_PROBE=yes")
	cmd.Stdin = bytes.NewReader(b)
	data, err := cmd.Output()
	if err != nil || !strings.Contains(string(data), "PROBE busy") {
		t.Fatalf("occupied port %v %s", err, data)
	}
}
