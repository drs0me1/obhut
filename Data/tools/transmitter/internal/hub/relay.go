package hub

import (
	"log"
	"net"
	"slices"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

func yamuxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 20 * time.Second
	cfg.ConnectionWriteTimeout = 30 * time.Second
	cfg.MaxStreamWindowSize = proto.StreamWindow
	cfg.LogOutput = nil
	cfg.Logger = log.New(discard{}, "", 0)
	return cfg
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// serveSession accepts streams from one agent until the session dies.
func (h *Hub) serveSession(ac *AgentConn) {
	defer func() {
		ac.sess.Close()
		h.reg.Remove(ac)
		log.Printf("ajan ayrıldı: %s", ac.Name)
	}()
	for {
		st, err := ac.sess.AcceptStream()
		if err != nil {
			return
		}
		go h.handleStream(ac, st)
	}
}

func (h *Hub) handleStream(ac *AgentConn, st *yamux.Stream) {
	s := proto.NewStream(st)
	st.SetReadDeadline(time.Now().Add(10 * time.Second))
	var hdr proto.Msg
	if err := s.Recv(&hdr); err != nil {
		s.Close()
		return
	}
	st.SetReadDeadline(time.Time{})
	switch hdr.T {
	case proto.THello:
		h.serveControl(ac, s, hdr)
	case proto.TDial:
		h.relayDial(ac, s, hdr.Rule)
	default:
		s.Close()
	}
}

// serveControl handles the agent's control stream for the life of the session.
func (h *Hub) serveControl(ac *AgentConn, s *proto.Stream, hello proto.Msg) {
	ac.mu.Lock()
	ac.ctrl = s
	ac.os, ac.version, ac.via = hello.OS, hello.Version, hello.Via
	ac.connectedAt, ac.lastSeen = time.Now(), time.Now()
	ac.mu.Unlock()
	log.Printf("ajan bağlandı: %s (%s, %s)", ac.Name, hello.OS, hello.Version)
	if err := s.Send(proto.Msg{T: proto.TRules, Rules: h.store.Rules()}); err != nil {
		ac.sess.Close()
		return
	}
	if addrs := h.hubAddrs(); len(addrs) > 0 {
		if err := s.Send(proto.Msg{T: proto.THubAddrs, HubAddrs: addrs}); err != nil {
			ac.sess.Close()
			return
		}
	}
	for {
		var m proto.Msg
		if err := s.Recv(&m); err != nil {
			// Control stream gone: drop the whole session so the agent reconnects.
			ac.sess.Close()
			return
		}
		ac.touch()
		switch m.T {
		case proto.TPing:
			s.Send(proto.Msg{T: proto.TPong})
		case proto.TServices:
			ac.mu.Lock()
			ac.services, ac.scannedAt = m.Items, time.Now()
			if ac.scanWait != nil {
				close(ac.scanWait)
				ac.scanWait = nil
			}
			ac.mu.Unlock()
		case proto.THubAddrsOK:
			log.Printf("ajan adres listesini aldı: %s", ac.Name)
		case proto.TProbeResult:
			h.recordProbe(ac, m)
		case proto.TRuleError:
			ac.mu.Lock()
			if ac.ruleErrors == nil {
				ac.ruleErrors = map[string]string{}
			}
			if m.Msg == "" {
				delete(ac.ruleErrors, m.Rule)
			} else {
				ac.ruleErrors[m.Rule] = m.Msg
			}
			ac.mu.Unlock()
		}
	}
}

// relayDial connects a "dial" stream from src to a fresh "accept" stream on
// the rule's target agent and pipes the two.
func (h *Hub) relayDial(src *AgentConn, s *proto.Stream, ruleID string) {
	fail := func(msg string) {
		s.Send(proto.Msg{T: proto.TErr, Msg: msg})
		s.Close()
	}
	rule, ok := h.store.Rule(ruleID)
	if !ok || !rule.Enabled {
		fail("kural yok ya da devre dışı")
		return
	}
	if rule.ListenAgent != src.Name {
		fail("bu kural bu ajana ait değil")
		return
	}
	if rule.TargetAgent == ServerAgent {
		h.relayServer(s, rule)
		return
	}
	target := h.reg.Get(rule.TargetAgent)
	if target == nil {
		fail("hedef ajan çevrimdışı: " + rule.TargetAgent)
		return
	}
	ts, err := target.sess.OpenStream()
	if err != nil {
		fail("hedef ajana akış açılamadı: " + err.Error())
		return
	}
	t := proto.NewStream(ts)
	if err := t.Send(proto.Msg{T: proto.TAccept, Rule: rule.ID, Target: rule.Target}); err != nil {
		t.Close()
		fail("hedef ajana yazılamadı")
		return
	}
	ts.SetReadDeadline(time.Now().Add(15 * time.Second))
	var reply proto.Msg
	if err := t.Recv(&reply); err != nil {
		t.Close()
		fail("hedef ajan yanıt vermedi")
		return
	}
	ts.SetReadDeadline(time.Time{})
	if reply.T != proto.TOK {
		t.Close()
		fail(reply.Msg)
		return
	}
	if err := s.Send(proto.Msg{T: proto.TOK}); err != nil {
		t.Close()
		s.Close()
		return
	}
	proto.Pipe(s, t)
}

// relayServer connects a tunnel to one of this server's allowed addresses (ServerAgent): the hub dials it
// itself, so the listing agent needs nothing on this server.
func (h *Hub) relayServer(s *proto.Stream, rule proto.Rule) {
	if !slices.Contains(h.cfg.ServerTargets, rule.Target) {
		s.Send(proto.Msg{T: proto.TErr, Msg: "bu adrese sunucuda ulaşılamaz: " + rule.Target})
		s.Close()
		return
	}
	conn, err := net.DialTimeout("tcp", rule.Target, 10*time.Second)
	if err != nil {
		s.Send(proto.Msg{T: proto.TErr, Msg: "sunucudaki servise bağlanılamadı: " + rule.Target})
		s.Close()
		return
	}
	if err := s.Send(proto.Msg{T: proto.TOK}); err != nil {
		conn.Close()
		s.Close()
		return
	}
	proto.Pipe(s, conn)
}

// lanIP returns the first non-loopback IPv4 address, for the port-forward hint.
func lanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if v4 := ipn.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
					return v4.String()
				}
			}
		}
	}
	return ""
}

// recordProbe stores an active probe result on the agent's service entry
// and hands it to the API call waiting for it, if any.
func (h *Hub) recordProbe(ac *AgentConn, m proto.Msg) {
	port := proto.Port(m.Target)
	ac.mu.Lock()
	defer ac.mu.Unlock()
	if m.Msg == "" {
		for i := range ac.services {
			if proto.Port(ac.services[i].Addr) == port {
				ac.services[i].Kind, ac.services[i].Label, ac.services[i].Probed = m.Kind, m.Detail, true
			}
		}
	}
	if ch, ok := ac.probeWait[port]; ok {
		delete(ac.probeWait, port)
		select {
		case ch <- m:
		default:
		}
	}
}
