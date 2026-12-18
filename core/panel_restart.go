package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type restartTarget struct {
	end  fleetEnd
	role string
	unit string
}

type restartResult struct {
	Role  string `json:"role"`
	Host  string `json:"host"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// Only the stored topology determines host addresses and unit names.
// Bring the listening end up first. Never redeploy or regenerate a PSK.
func (s *panelServer) restartTargets(t topology, l topoLink, standby bool) ([]restartTarget, error) {
	if l.Tunnel == "" || !tunnelNameRE.MatchString(l.Tunnel) || l.A == l.B {
		return nil, errors.New("ابتدا کابل را اعمال کنید")
	}
	hub := kernelHub(t, l)
	ir, err := s.endOf(t, hub)
	if err != nil {
		return nil, err
	}
	kh, err := s.endOf(t, otherEnd(l, hub))
	if err != nil {
		return nil, err
	}
	if roleOf(t, ir.node) != "iran" || roleOf(t, kh.node) != "kharej" {
		return nil, errors.New("دو سمت کابل معتبر نیستند")
	}
	unit := "midos-tunnel@" + l.Tunnel + ".service"
	if l.Kind == "kernel" && l.Tunnel == "kernel" {
		unit = "Midos-tunnel.service"
	} else if l.Kind != "direct" {
		return nil, errors.New("دو سمت کابل معتبر نیستند")
	}
	targets := []restartTarget{{kh, "kharej", unit}, {ir, "iran", unit}}
	if l.Reverse || l.Kind == "kernel" {
		targets[0], targets[1] = targets[1], targets[0]
	}
	if standby {
		if l.Kind != "direct" || l.Fallback == nil || !tunnelNameRE.MatchString(l.backupName()) {
			return nil, errors.New("مسیر پشتیبان معتبر نیست")
		}
		b, err := s.endOf(t, l.backupID(t))
		if err != nil {
			return nil, err
		}
		if roleOf(t, b.node) != "kharej" {
			return nil, errors.New("مسیر پشتیبان معتبر نیست")
		}
		targets = append(targets, restartTarget{b, "standby", "midos-tunnel@" + l.backupName() + ".service"})
	}
	return targets, nil
}

func (s *panelServer) handleFleetRestart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID      string `json:"id"`
		Tunnel  string `json:"tunnel"`
		Standby bool   `json:"standby"`
	}
	if err := readJSON(r, &req); err != nil || req.ID == "" {
		jsonError(w, http.StatusBadRequest, "bad request")
		return
	}
	if !s.restartMu.TryLock() {
		jsonError(w, http.StatusConflict, "ری‌استارت دیگری در حال اجراست")
		return
	}
	defer s.restartMu.Unlock()
	t := s.loadTopology()
	l, ok := linkByID(t, req.ID)
	if !ok || req.Tunnel != l.Tunnel {
		jsonError(w, http.StatusConflict, "این کابل پیدا نشد؛ صفحه را تازه کنید")
		return
	}
	targets, err := s.restartTargets(t, l, req.Standby)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Finish the pair even if the browser disconnects during the interruption.
	results := make([]restartResult, 0, len(targets))
	failed := false
	for _, target := range targets {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		unit := shQuote(target.unit)
		cmd := "systemctl restart " + unit + " && systemctl is-active --quiet " + unit
		out, err := runOut(ctx, target.end.ex, cmd)
		cancel()
		res := restartResult{Role: target.role, Host: nodeName(target.end.node), OK: err == nil}
		if err != nil {
			failed = true
			res.Error = firstNonEmpty(tailLines(out, 3), err.Error())
		}
		results = append(results, res)
		s.audit(r, "fleet-restart", fmt.Sprintf("%s %s %s ok=%t", l.ID, target.end.node.ID, target.unit, res.OK))
	}
	if failed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "ری‌استارت کامل نشد", "results": results})
		return
	}
	jsonOK(w, map[string]any{"results": results})
}
