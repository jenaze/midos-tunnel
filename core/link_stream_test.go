package main

import (
	"net"
	"fmt"
	"io"
	"time"
	"testing"
)

func TestLinkExchange(t *testing.T) {
	a,b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() {
		defer b.Close()
		kind,_,_,err := readStreamOpen(b)
		if err == nil && kind == kindLinkTest {
			serveLinkTest(b)
		}
	}()
	r,err := measureLink(a,1)
	if err != nil || r.RTT <= 0 || r.Upload <= 0 || r.Download <= 0 {
		t.Fatalf("exchange failed %+v %v",r,err)
	}
}

func TestLinkSizeBounds(t *testing.T) {
	if testSize(0) != 0 || testSize(4) != 0 || testSize(3) != 256<<20 {
		t.Fatal("invalid transfer limits")
	}
}

func TestHighPortHalfClose(t *testing.T) {
	ln,err := net.Listen("tcp","127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func(){
		c,err := ln.Accept()
		if err != nil { return }
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(8*time.Second))
		data,err := io.ReadAll(c)
		if err == nil && string(data) == "request" {
			_,_ = c.Write([]byte("response"))
		}
	}()
	port := freePort(t)
	endpoint := fmt.Sprintf("127.0.0.1:%d",freePort(t))
	startPair(t,&Config{Mode:"server",PSK:testPSK,TCPListen:endpoint,
		Ports:[]string{"65535="+ln.Addr().String()}},
		&Config{Mode:"client",PSK:testPSK,Carriers:1,
		Endpoints:[]Endpoint{{"tcp",endpoint}},Ports:[]string{fmt.Sprintf("%d:65535",port)}})
	c,err := net.DialTimeout("tcp",fmt.Sprintf("127.0.0.1:%d",port),3*time.Second)
	if err != nil { t.Fatal(err) }
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(8*time.Second))
	if _,err = c.Write([]byte("request")); err != nil { t.Fatal(err) }
	if err = c.(*net.TCPConn).CloseWrite(); err != nil { t.Fatal(err) }
	response,err := io.ReadAll(c)
	if err != nil || string(response) != "response" {
		t.Fatalf("half-close response %q: %v",response,err)
	}
}
