package hub

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// The server itself is a target only for the addresses the unit names, never a listener, and no agent may
// take its name.
func TestServerTargetRules(t *testing.T) {
	h := newTestHub(t, Config{ServerTargets: []string{"127.0.0.1:62110"}})
	c := newTestClient(t, h)
	if code, _ := c.do("POST", "/api/v1/agents", map[string]string{"name": ServerAgent}); code != 400 {
		t.Fatalf("sunucunun adı ajan olamaz: %d", code)
	}
	c.do("POST", "/api/v1/agents", map[string]string{"name": "mac"})
	rule := func(listenAgent, target string) int {
		code, _ := c.do("POST", "/api/v1/rules", map[string]any{"listen_agent": listenAgent, "listen": "127.0.0.1:3000",
			"target_agent": ServerAgent, "target": target, "enabled": true})
		return code
	}
	if code := rule("mac", "127.0.0.1:22"); code != 400 {
		t.Fatalf("listede olmayan sunucu adresi reddedilmeli: %d", code)
	}
	if code := rule(ServerAgent, "127.0.0.1:62110"); code != 400 {
		t.Fatalf("sunucu dinleyen olamaz: %d", code)
	}
	if code := rule("mac", "127.0.0.1:62110"); code != 201 {
		t.Fatalf("izinli sunucu adresi kabul edilmeli: %d", code)
	}
	_, status := c.do("GET", "/api/v1/status", nil)
	if status["server_agent"] != ServerAgent || len(status["server_targets"].([]any)) != 1 {
		t.Fatalf("durum sunucu hedeflerini göstermeli: %v", status)
	}
	for _, v := range h.ruleViews() {
		if v.TargetAgent == ServerAgent && !v.TargetOnline {
			t.Fatal("sunucu hedefi her zaman çevrimiçi sayılmalı")
		}
	}
	// Without a list nothing on the server is reachable.
	bare := newTestHub(t, Config{})
	st := &State{Agents: []AgentRecord{{Name: "mac"}}}
	r := proto.Rule{ListenAgent: "mac", Listen: ":3000", TargetAgent: ServerAgent, Target: "127.0.0.1:62110"}
	if err := normalizeRule(st, bare.cfg.ServerTargets, &r); err == nil {
		t.Fatal("liste boşken sunucuya tünel kurulmamalı")
	}
}

// A tunnel to the server is piped by the hub to the allowed address; any other address is refused.
func TestRelayServerPipesOnlyAllowedAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		line, _ := bufio.NewReader(conn).ReadString('\n')
		conn.Write([]byte("yanit:" + line))
		conn.Close()
	}()
	h := newTestHub(t, Config{ServerTargets: []string{ln.Addr().String()}})

	relay := func(target string) (*proto.Stream, proto.Msg) {
		a, b := net.Pipe()
		go h.relayServer(proto.NewStream(b), proto.Rule{ID: "r00000001", TargetAgent: ServerAgent, Target: target})
		s := proto.NewStream(a)
		a.SetDeadline(time.Now().Add(5 * time.Second))
		var m proto.Msg
		if err := s.Recv(&m); err != nil {
			t.Fatal(err)
		}
		return s, m
	}
	if _, m := relay("127.0.0.1:1"); m.T != proto.TErr || !strings.Contains(m.Msg, "ulaşılamaz") {
		t.Fatalf("listede olmayan adres reddedilmeli: %+v", m)
	}
	s, m := relay(ln.Addr().String())
	if m.T != proto.TOK {
		t.Fatalf("izinli adres bağlanmalı: %+v", m)
	}
	s.Write([]byte("merhaba\n"))
	got, _ := bufio.NewReader(s).ReadString('\n')
	if got != "yanit:merhaba\n" {
		t.Fatalf("veri iki yönde taşınmalı: %q", got)
	}
}
