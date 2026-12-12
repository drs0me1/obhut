package agent

import (
	"context"

	"github.com/drs0me1/transmitter/internal/proto"
)

func portOf(addr string) string { return proto.Port(addr) }

// applyProbed copies stored probe results onto the current listening list
// (matched by port) and forgets results for ports no longer listening.
func applyProbed(items []proto.Service, probed map[string]proto.Service) []proto.Service {
	seen := map[string]bool{}
	out := make([]proto.Service, len(items))
	for i, it := range items {
		if r, ok := probed[portOf(it.Addr)]; ok {
			it.Kind, it.Label, it.Probed = r.Kind, r.Label, true
			seen[portOf(it.Addr)] = true
		}
		out[i] = it
	}
	for p := range probed {
		if !seen[p] {
			delete(probed, p)
		}
	}
	return out
}

// handleProbe answers one TProbe: only a port this agent reported, one
// probe at a time, result stored for later service reports.
func (s *session) handleProbe(ctx context.Context, target string) {
	port := portOf(target)
	s.mu.Lock()
	known := s.lastPorts[port]
	s.mu.Unlock()
	if port == "" || !known {
		s.ctrl.Send(proto.Msg{T: proto.TProbeResult, Target: target, Msg: "port bu ajanın dinleme listesinde yok"})
		return
	}
	s.probeMu.Lock() // one probe at a time
	kind, detail, err := probe(ctx, target)
	s.probeMu.Unlock()
	if err != nil {
		s.ctrl.Send(proto.Msg{T: proto.TProbeResult, Target: target, Msg: err.Error()})
		return
	}
	label := detail
	if label == "" {
		label = "tanınamadı"
	}
	s.mu.Lock()
	if s.probed == nil {
		s.probed = map[string]proto.Service{}
	}
	s.probed[port] = proto.Service{Kind: kind, Label: label, Probed: true}
	s.mu.Unlock()
	s.ctrl.Send(proto.Msg{T: proto.TProbeResult, Target: target, Kind: kind, Detail: label})
}
