package main

import (
	"net"
	"fmt"
	"testing"
	"time"
)

func TestBondConfig(t *testing.T) {
	a:=BondPath{"127.0.0.1","127.0.0.1"}
	for _,b:=range []BondPath{{"127.0.0.2",a.Abroad},{a.Iran,"127.0.0.2"},{"127.0.0.2","127.0.0.2"}} {
		c:=Config{BondMode:"balance",BondPaths:[]BondPath{a,b}}
		if c.normalizeBond()!=nil || c.Carriers!=2 || c.MuxVersion!=2 { t.Fatal(b) }
	}
	for _,b:=range []BondPath{a,{"0.0.0.0",a.Abroad},{a.Iran,"bad"}} {
		c:=Config{BondMode:"stripe",BondPaths:[]BondPath{a,b}}
		if c.normalizeBond()==nil { t.Fatal(b) }
	}
}

func TestBondRelay(t *testing.T) {
	for _,reverse:=range []bool{false,true} {
		svc,local:=freePort(t),freePort(t)
		echoServer(t,svc)
		paths:=[]BondPath{{"127.0.0.1","127.0.0.1"},{"127.0.0.2","127.0.0.2"}}
		srv:=&Config{Mode:"server",PSK:testPSK,Targets:"127.0.0.1",Ports:[]string{fmt.Sprint(svc)},Reverse:reverse,BondMode:"stripe",BondPaths:paths}
		cli:=&Config{Mode:"client",PSK:testPSK,Ports:[]string{fmt.Sprintf("%d:%d",local,svc)},Reverse:reverse,BondMode:"stripe",BondPaths:paths}
		lst,dial:=srv,cli
		if reverse { lst,dial=cli,srv }
		port:=freePort(t)
		lst.TCPListen=fmt.Sprintf("0.0.0.0:%d",port)
		dial.Endpoints=[]Endpoint{{"tcp",fmt.Sprintf("127.0.0.1:%d",port)}}
		for _,cfg:=range []*Config{lst,dial} {
			if err:=cfg.normalize(); err!=nil { t.Fatal(err) }
		}
		if reverse {
			go func(){ _=runClient(cli) }()
			time.Sleep(300*time.Millisecond)
			go func(){ _=runServer(srv) }()
			time.Sleep(time.Second)
		} else { startPair(t,srv,cli) }
		relayRoundTrip(t,local,1024*1024+57)
	}
}

func TestIndependentPaths(t *testing.T) {
	for _,tr:=range []string{"tcp","kcp","quic","dns"} {
		t.Run(tr,func(t *testing.T){
			paths:=[]BondPath{{"127.0.0.1","127.0.0.1"},{"127.0.0.2","127.0.0.1"},{"127.0.0.1","127.0.0.2"}}
			port:=freeUDPPort(t)
			if tr=="tcp" { port=freePort(t) }
			addr:=fmt.Sprintf("0.0.0.0:%d",port)
			srv:=&Config{Mode:"server",PSK:testPSK,Ports:[]string{"12345"},BondMode:"balance",BondPaths:paths,ServerName:"www.example.com"}
			setListener(srv,tr,addr)
			cli:=&Config{Mode:"client",PSK:testPSK,Insecure:true,ServerName:srv.ServerName,Ports:[]string{"12345"},BondMode:"balance",BondPaths:paths,Endpoints:[]Endpoint{{tr,addr}}}
			if err:=cli.normalize(); err!=nil { t.Fatal(err) }
			go func(){ _=runServer(srv) }()
			time.Sleep(300*time.Millisecond)
			p:=newCarrierPool(cli)
			defer p.closeAll()
			end:=time.Now().Add(10*time.Second)
			for len(p.livePaths())!=3 {
				if time.Now().After(end) { t.Fatalf("expected 3 paths, got %d",len(p.livePaths())) }
				time.Sleep(50*time.Millisecond)
			}
			seen:=map[string]bool{}
			for range paths {
				st,err:=p.openTCP()
				if err!=nil { t.Fatal(err) }
				a,_,_:=net.SplitHostPort(st.LocalAddr().String())
				b,_,_:=net.SplitHostPort(st.RemoteAddr().String())
				seen[a+"-"+b]=true
				st.Close()
			}
			for _,pair:=range paths {
				if !seen[pair.Iran+"-"+pair.Abroad] { t.Fatalf("missing pair %v in %v",pair,seen) }
			}
			if tr=="tcp" {
				b,err:=openBond(p.livePaths())
				if err!=nil { t.Fatal(err) }
				defer b.Close()
				if _,err=measureLink(b,1); err!=nil { t.Fatal(err) }
			}
		})
	}
}
