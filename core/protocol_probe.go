package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// A probe lives in a separate, time-limited process on each fleet node.
// It has no forwarded ports, configuration files or persistent service.
var probeReady func()
var probeICMP bool
var probeRunning atomic.Bool

type probeSpec struct {
	Streams  int
	Protocol string
	Port     int
	Size     int
	Peer     string
	Secret   string
	Listen   bool
}

func (p probeSpec) valid() bool {
	if p.Streams != 0 && p.Streams != 1 && p.Streams != 4 {
		return false
	}
	switch p.Protocol {
	case "gre", "esp", "espudp", "fou", "ipsec":
	default:
		if !transports[p.Protocol] {
			return false
		}
	}
	return p.Size >= 1 && p.Size <= 3 && ((p.Protocol == "icmp" && p.Port == 0) ||
		(p.Protocol != "icmp" && p.Port > 0 && p.Port <= 65535))
}

// Kernel measurements use a private address of the matching live peer only.
func kernelAddresses(p probeSpec) (string, string, error) {
	cfg, err := shellConfig(kernelConfigPathVar)
	if err == nil && cfg["TUNNEL_MODE"] == p.Protocol {
		count, _ := strconv.Atoi(cfg["PEER_COUNT"])
		for i := 1; i <= count; i++ {
			k := "PEER_" + strconv.Itoa(i) + "_"
			if cfg[k+"ENABLED"] != "1" || cfg[k+"IP"] != p.Peer {
				continue
			}
			local, remote := cfg[k+"LOCAL"], cfg[k+"REMOTE"]
			dev, e := net.InterfaceByName(cfg[k+"IFACE"])
			if e != nil || dev.Flags&net.FlagUp == 0 || net.ParseIP(remote) == nil {
				continue
			}
			addrs, _ := dev.Addrs()
			for _, addr := range addrs {
				ip, network, e := net.ParseCIDR(addr.String())
				if e == nil && ip.String() == local && network.Contains(net.ParseIP(remote)) {
					return local, remote, nil
				}
			}
		}
	}
	return "", "", errors.New("kernel-inactive")
}

func probeConfig(p probeSpec) (*Config, error) {
	tr, host, bind := p.Protocol, p.Peer, "0.0.0.0"
	if !transports[tr] {
		var err error
		bind, host, err = kernelAddresses(p)
		if err != nil {
			return nil, err
		}
		tr = "tcp"
	}
	port := strconv.Itoa(p.Port)
	c := &Config{Mode: "client", PSK: p.Secret, Carriers: 1, ServerName: "www.cloudflare.com", Insecure: true}
	if tr == "ws" {
		c.WSPath = "/midos-probe"
	}
	if p.Listen {
		c.Mode = "server"
		if tr == "ssh" {
			c.TCPListen = net.JoinHostPort(bind, port)
		} else {
			setListener(c, tr, net.JoinHostPort(bind, port))
		}
	} else {
		ep := Endpoint{Transport: tr, Server: net.JoinHostPort(host, port)}
		if tr == "icmp" {
			ep.Server = host
		}
		if tr == "ssh" {
			c.SSHUser = "probe"
			c.SSHPassword = p.Secret + "-ssh"
		}
		c.Endpoints = []Endpoint{ep}
	}
	return c, c.normalize()
}

func probeMain() {
	log.SetOutput(io.Discard)
	time.AfterFunc(100*time.Second, func() { os.Exit(1) })
	var p probeSpec
	if json.NewDecoder(io.LimitReader(os.Stdin, 8192)).Decode(&p) != nil || !p.valid() || len(p.Secret) < 24 {
		fmt.Println("PROBE invalid")
		return
	}
	probeICMP = p.Protocol == "icmp"
	c, err := probeConfig(p)
	if err != nil {
		fmt.Println("PROBE unavailable")
		return
	}
	if p.Listen {
		probeReady = func() { fmt.Println("PROBE ready") }
		err = probeListen(c, p)
		if errors.Is(err, syscall.EADDRINUSE) {
			fmt.Println("PROBE busy")
		} else if err != nil {
			fmt.Println("PROBE bind")
		}
		return
	}
	result, err := probeDial(c, p)
	if err != nil {
		fmt.Println("PROBE failed")
		return
	}
	data, _ := json.Marshal(result)
	fmt.Println("PROBE result", string(data))
}

func probeDial(c *Config, p probeSpec) (linkResult, error) {
	var zero linkResult
	conn, err := dialCarrier(c, c.Endpoints[0])
	if err != nil {
		return zero, err
	}
	defer conn.Close()
	if err = clientHandshake(conn, c.PSK); err != nil {
		return zero, err
	}
	s, err := carrierMux(conn, c, true)
	if err != nil {
		return zero, err
	}
	defer s.Close()
	if p.Streams > 0 {
		return measureLoaded(s, p)
	}
	st, err := s.OpenStream()
	if err != nil {
		return zero, err
	}
	defer st.Close()
	r, err := measureLink(st, byte(p.Size))
	if err == nil {
		_, _ = st.Write([]byte{1})
		_ = st.SetReadDeadline(time.Now().Add(2 * time.Second))
		var ack [1]byte
		_, _ = st.Read(ack[:])
	}
	return r, err
}

func probeListen(c *Config, p probeSpec) error {
	protocol := p.Protocol
	finished := make(chan struct{}, 1)
	accept := func(conn *carrier) {
		defer conn.Close()
		if serverHandshake(conn, c.PSK) != nil {
			return
		}
		s, err := carrierMux(conn, c, false)
		if err != nil {
			return
		}
		defer s.Close()
		if p.Streams > 0 {
			serveLoaded(s, p)
			select {
			case finished <- struct{}{}:
			default:
			}
			return
		}
		st, err := s.AcceptStream()
		if err != nil {
			return
		}
		defer st.Close()
		_ = st.SetReadDeadline(time.Now().Add(10 * time.Second))
		kind, _, _, err := readStreamOpen(st)
		if err == nil && kind == kindLinkTest {
			serveLinkTest(st)
			_ = st.SetReadDeadline(time.Now().Add(4 * time.Second))
			var ack [1]byte
			if _, err := io.ReadFull(st, ack[:]); err == nil {
				_, _ = st.Write(ack[:])
			}
			select {
			case finished <- struct{}{}:
			default:
			}
		}
	}
	fail := make(chan error, 1)
	go func() {
		if protocol == "ssh" {
			fail <- probeSSH(c, accept)
		} else {
			fail <- listenCarriers(c, accept)
		}
	}()
	select {
	case err := <-fail:
		return err
	case <-finished:
		return nil
	}
}

// A temporary SSH endpoint accepts only the benchmark channel. No shell,
// system user credentials or arbitrary forwarding destinations are involved.
type probeChannel struct {
	ssh.Channel
	raw net.Conn
}

func (c probeChannel) LocalAddr() net.Addr                { return c.raw.LocalAddr() }
func (c probeChannel) RemoteAddr() net.Addr               { return c.raw.RemoteAddr() }
func (c probeChannel) SetDeadline(t time.Time) error      { return c.raw.SetDeadline(t) }
func (c probeChannel) SetReadDeadline(t time.Time) error  { return c.raw.SetReadDeadline(t) }
func (c probeChannel) SetWriteDeadline(t time.Time) error { return c.raw.SetWriteDeadline(t) }

func probeSSH(c *Config, accept func(*carrier)) error {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	key, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return err
	}
	sc := &ssh.ServerConfig{PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if m.User() == "probe" && subtle.ConstantTimeCompare(p, []byte(c.PSK+"-ssh")) == 1 {
			return nil, nil
		}
		return nil, errors.New("denied")
	}}
	sc.AddHostKey(key)
	ln, err := net.Listen("tcp", c.TCPListen)
	if err != nil {
		return err
	}
	defer ln.Close()
	probeReady()
	return acceptLoop(ln, func(raw net.Conn) {
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(15 * time.Second))
		s, chans, requests, e := ssh.NewServerConn(raw, sc)
		if e != nil {
			return
		}
		defer s.Close()
		go ssh.DiscardRequests(requests)
		ch, ok := <-chans
		if !ok || ch.ChannelType() != "direct-tcpip" {
			return
		}
		stream, req, e := ch.Accept()
		if e != nil {
			return
		}
		go ssh.DiscardRequests(req)
		_ = raw.SetDeadline(time.Time{})
		accept(&carrier{Conn: probeChannel{stream, raw}})
	})
}

type probeOutput struct {
	buf   bytes.Buffer
	ready chan struct{}
}

func (w *probeOutput) String() string { return w.buf.String() }
func (w *probeOutput) Write(b []byte) (int, error) {
	n, err := w.buf.Write(b)
	if w.ready != nil && strings.Contains(w.String(), "PROBE ready\n") {
		close(w.ready)
		w.ready = nil
	}
	return n, err
}

func runProbeWorker(ctx context.Context, e fleetEnd, p probeSpec, ready chan struct{}) string {
	input, _ := json.Marshal(p)
	w := &probeOutput{ready: ready}
	err := e.ex.Run(ctx, "exec "+remoteBin+" --protocol-probe", bytes.NewReader(input), w)
	if err != nil && !strings.Contains(w.String(), "PROBE ") {
		return "worker"
	}
	return strings.TrimSpace(w.String())
}

func probeError(out string) string {
	switch {
	case strings.Contains(out, "PROBE busy"):
		return "پورت اشغال است؛ پورت دیگری وارد کنید"
	case strings.Contains(out, "PROBE unavailable"):
		return "تونل کرنلی متناظر بین این دو سرور فعال نیست"
	case strings.Contains(out, "PROBE bind"):
		return "اتصال به پورت یا سوکت ممکن نشد؛ مجوز و پورت را بررسی کنید"
	case out == "worker":
		return "اجرای ابزار تست روی سرور ممکن نشد؛ نسخه و دسترسی سرور را بررسی کنید"
	}
	return "پاسخ کامل دریافت نشد؛ مسیر، فایروال یا حجم آزمون را بررسی کنید"
}

func (s *panelServer) handleProtocolProbe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From, To, Protocol  string
		Port, Size, Streams int
	}
	if readJSON(r, &req) != nil || req.From == req.To {
		jsonError(w, 400, "دو سرور متفاوت انتخاب کنید")
		return
	}
	p := probeSpec{Streams: req.Streams, Protocol: req.Protocol, Port: req.Port, Size: req.Size, Secret: randomToken(32)}
	if !p.valid() {
		jsonError(w, 400, "پورت یا پروتکل نامعتبر است")
		return
	}
	top := s.loadTopology()
	src, a := s.endOf(top, req.From)
	dst, b := s.endOf(top, req.To)
	if a != nil || b != nil || src.host == "" || dst.host == "" || src.host == dst.host {
		jsonError(w, 400, "دو سرور آماده با آدرس مجزا لازم است")
		return
	}
	if !probeRunning.CompareAndSwap(false, true) {
		jsonError(w, 409, "آزمون دیگری در حال اجراست")
		return
	}
	defer probeRunning.Store(false)
	ctx, cancel := context.WithTimeout(r.Context(), 105*time.Second)
	defer cancel()
	ready := make(chan struct{})
	done := make(chan string, 1)
	server := p
	server.Peer, server.Listen = src.host, true
	go func() { done <- runProbeWorker(ctx, dst, server, ready) }()
	select {
	case result := <-done:
		jsonError(w, 502, probeError(result))
		return
	case <-ready:
	case <-time.After(20 * time.Second):
		jsonError(w, 504, "زمان آماده‌سازی سرور تمام شد")
		return
	case <-ctx.Done():
		return
	}
	p.Peer = dst.host
	out := runProbeWorker(ctx, src, p, nil)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	var result linkResult
	_, raw, ok := strings.Cut(out, "PROBE result ")
	if !ok || json.Unmarshal([]byte(raw), &result) != nil || result.Streams != p.Streams || result.RTT <= 0 || result.Upload <= 0 || result.Download <= 0 {
		jsonError(w, 502, probeError(out))
		return
	}
	jsonOK(w, result)
}
