package main

import (
	"errors"
	"log"
	"net"
	"time"

	"github.com/xtaci/smux"
)

// Capture notifications before trying either pool, so connection setup cannot
// miss a carrier that arrived between the availability check and the wait.
func (p *carrierPool) signal() <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ready
}

func (p *carrierPool) immediate() *smux.Stream {
	if !p.cfg.dials() {
		st, _ := p.acceptedUntil(time.Time{})
		return st
	}
	return p.bestReady(int(p.next.Add(1) % uint64(len(p.slots))))
}

// Keep both paths warm. Only new streams change route; never replay bytes.
func (p *carrierPool) preferredStream() (*smux.Stream, error) {
	var timer *time.Timer
	for {
		a, b := p.signal(), p.standby.signal()
		if st := p.immediate(); st != nil {
			if p.onBackup.Swap(false) { log.Print("primary carrier available again") }
			return st, nil
		}
		if st := p.standby.immediate(); st != nil {
			if !p.onBackup.Swap(true) { log.Print("primary unavailable, using standby carrier") }
			return st, nil
		}
		if timer == nil {
			wait := dialTimeout
			if !p.cfg.dials() { wait = reverseWait }
			timer = time.NewTimer(wait)
			defer timer.Stop()
		}
		select {
		case <-a:
		case <-b:
		case <-p.stop:
			return nil, net.ErrClosed
		case <-timer.C:
			return nil, errors.New("no primary or standby carrier")
		}
	}
}
