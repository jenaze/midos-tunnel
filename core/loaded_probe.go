package main

import (
	"fmt"
	"io"
	"net"
	"sort"
	"time"
)

// This exchange runs only in the two disposable authenticated lab workers.
// One control stream measures application RTT alongside N bulk streams.
// Split a fixed byte budget so increasing parallelism never increases volume.
func labStreams(s streamMux, p probeSpec) ([]net.Conn, error) {
	deadline := time.Now().Add(75 * time.Second)
	s.SetDeadline(deadline)
	streams := make([]net.Conn, p.Streams+1)
	for i := range streams {
		var err error
		if p.Listen {
			streams[i], err = s.AcceptStream()
		} else {
			streams[i], err = s.OpenStream()
		}
		if err != nil {
			return nil, err
		}
		streams[i].SetDeadline(deadline)
		// A QUIC stream is not visible to the peer until the first write.
		var hello [1]byte
		if p.Listen {
			_, err = io.ReadFull(streams[i], hello[:])
		} else {
			_, err = streams[i].Write(hello[:])
		}
		if err != nil {
			return nil, err
		}
	}
	return streams, nil
}

func serveLoaded(s streamMux, p probeSpec) {
	streams, err := labStreams(s, p)
	if err != nil {
		return
	}
	n := testSize(byte(p.Size)) / int64(p.Streams)
	for _, st := range streams[1:] {
		go func() {
			defer st.Close()
			var b [1]byte
			if _, err := io.CopyN(io.Discard, st, n); err != nil {
				return
			}
			if _, err := st.Write([]byte{1}); err != nil {
				return
			}
			if _, err := io.ReadFull(st, b[:]); err != nil {
				return
			}
			_ = sendSample(st, n)
		}()
	}
	var b [1]byte
	for {
		if _, err := io.ReadFull(streams[0], b[:]); err != nil {
			return
		}
		if b[0] == 0 {
			_, _ = streams[0].Write(b[:])
			_ = streams[0].SetReadDeadline(time.Now().Add(time.Second))
			_, _ = streams[0].Read(b[:])
			return
		}
		if _, err := streams[0].Write(b[:]); err != nil {
			return
		}
	}
}

func labEcho(c net.Conn) (float64, error) {
	start := time.Now()
	if _, err := c.Write([]byte{42}); err != nil {
		return 0, err
	}
	var b [1]byte
	if _, err := io.ReadFull(c, b[:]); err != nil || b[0] != 42 {
		return 0, fmt.Errorf("lab echo failed")
	}
	return float64(time.Since(start)) / 1e6, nil
}

func labTransfer(c net.Conn, n int64, upload bool) error {
	if upload {
		if err := sendSample(c, n); err != nil {
			return err
		}
		var ack [1]byte
		if _, err := io.ReadFull(c, ack[:]); err != nil || ack[0] != 1 {
			return fmt.Errorf("upload incomplete")
		}
		return nil
	}
	if _, err := c.Write([]byte{1}); err != nil {
		return err
	}
	_, err := io.CopyN(io.Discard, c, n)
	return err
}

func loadedPhase(streams []net.Conn, n int64, upload bool) (float64, float64, int, error) {
	bulk := streams[1:]
	start := time.Now()
	type completion struct {
		err     error
		elapsed time.Duration
	}
	done := make(chan completion, len(bulk))
	for _, c := range bulk {
		go func() { err := labTransfer(c, n/int64(len(bulk)), upload); done <- completion{err, time.Since(start)} }()
	}
	var samples []float64
	remaining := len(bulk)
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	var elapsed time.Duration
	for remaining > 0 {
		rtt, err := labEcho(streams[0])
		if err != nil {
			return 0, 0, 0, err
		}
		samples = append(samples, rtt)
	wait:
		for remaining > 0 {
			select {
			case result := <-done:
				if result.err != nil {
					return 0, 0, 0, result.err
				}
				remaining--
				elapsed = max(elapsed, result.elapsed)
			case <-ticker.C:
				break wait
			}
		}
	}
	sort.Float64s(samples)
	return float64(n) * 8 / 1e6 / elapsed.Seconds(), samples[(95*len(samples)-1)/100], len(samples), nil
}

func measureLoaded(s streamMux, p probeSpec) (linkResult, error) {
	r := linkResult{Streams: p.Streams}
	streams, err := labStreams(s, p)
	if err != nil {
		return r, err
	}
	var idle []float64
	for i := 0; i <= 20; i++ {
		v, e := labEcho(streams[0])
		if e != nil {
			return r, e
		}
		if i == 0 {
			continue
		}
		if len(idle) > 0 {
			delta := v - idle[len(idle)-1]
			r.Jitter += max(delta, -delta)
		}
		idle = append(idle, v)
	}
	sort.Float64s(idle)
	r.RTT = (idle[9] + idle[10]) / 2
	r.P95 = idle[18]
	r.Jitter /= 19
	n := testSize(byte(p.Size))
	r.Upload, r.UpP95, r.UpSamples, err = loadedPhase(streams, n, true)
	if err == nil {
		r.Download, r.DownP95, r.DownSamples, err = loadedPhase(streams, n, false)
		// Datagram sessions do not reliably signal a remote Close.
		streams[0].SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = streams[0].Write([]byte{0})
		var ack [1]byte
		_, _ = streams[0].Read(ack[:])
		_, _ = streams[0].Write([]byte{0})
	}
	return r, err
}
