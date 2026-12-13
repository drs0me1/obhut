package hub

import (
	"net"
	"testing"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

// helloAndNext connects a bare agent, reads the rules and returns the next control message, if one
// arrives within a short wait.
func helloAndNext(t *testing.T, h *Hub) (proto.Msg, bool) {
	t.Helper()
	p1, p2 := net.Pipe()
	srv, err := yamux.Server(p1, yamuxConfig())
	if err != nil {
		t.Fatal(err)
	}
	cli, err := yamux.Client(p2, yamuxConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cli.Close(); srv.Close() })
	ac := &AgentConn{Name: "w1", sess: srv, connectedAt: time.Now(), lastSeen: time.Now()}
	h.reg.Set(ac)
	go h.serveSession(ac)
	st, err := cli.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	ctrl := proto.NewStream(st)
	if err := ctrl.Send(proto.Msg{T: proto.THello, Agent: "w1", OS: "linux", Version: "test"}); err != nil {
		t.Fatal(err)
	}
	var rules proto.Msg
	if err := ctrl.Recv(&rules); err != nil || rules.T != proto.TRules {
		t.Fatalf("rules bekleniyordu: %+v %v", rules, err)
	}
	got := make(chan proto.Msg, 1)
	go func() {
		var m proto.Msg
		if ctrl.Recv(&m) == nil {
			got <- m
		}
	}()
	select {
	case m := <-got:
		return m, true
	case <-time.After(300 * time.Millisecond):
		return proto.Msg{}, false
	}
}

// DD-305: an agent learns the public name and then the listener's IP, both with the hub's own pin.
func TestHubAddrsCarryTheNameAndTheIPWithThePin(t *testing.T) {
	h := newTestHub(t, Config{PublicURL: "wss://tunnel.example.com:443", Listen: "203.0.113.7:443"})
	m, ok := helloAndNext(t, h)
	if !ok || m.T != proto.THubAddrs || len(m.HubAddrs) != 2 {
		t.Fatalf("iki adreslik liste bekleniyordu: %+v", m)
	}
	for i, want := range []string{"wss://tunnel.example.com:443", "wss://203.0.113.7:443"} {
		if a := m.HubAddrs[i]; a.URL != want || a.Fingerprint != h.fp {
			t.Fatalf("%d. adres ya da parmak izi yanlış: %+v", i, a)
		}
	}

	// Without a name the IP alone; a listener on every address or on loopback names no IP to send.
	h = newTestHub(t, Config{PublicURL: "wss://203.0.113.7:443", Listen: "203.0.113.7:443"})
	if m, ok := helloAndNext(t, h); !ok || len(m.HubAddrs) != 1 || m.HubAddrs[0].URL != "wss://203.0.113.7:443" {
		t.Fatalf("yalnız IP bekleniyordu: %+v", m)
	}
	for _, listen := range []string{":443", "0.0.0.0:443", "127.0.0.1:443"} {
		h = newTestHub(t, Config{PublicURL: "wss://203.0.113.7:443", Listen: listen})
		if m, ok := helloAndNext(t, h); ok {
			t.Fatalf("%s için liste gönderilmemeli: %+v", listen, m)
		}
	}
}
