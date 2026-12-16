package main

import (
	"net"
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
