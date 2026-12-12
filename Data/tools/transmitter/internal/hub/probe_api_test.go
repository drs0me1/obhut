package hub

import (
	"bytes"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

// fakeAgent speaks the agent side of the protocol over an in-memory yamux
// pair: hello, a services list, and probe replies.
func fakeAgent(t *testing.T, h *Hub, name string, services []proto.Service, reply func(target string) proto.Msg) {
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
	ac := &AgentConn{Name: name, sess: srv, connectedAt: time.Now(), lastSeen: time.Now()}
	h.reg.Set(ac)
	go h.serveSession(ac)
	st, err := cli.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	ctrl := proto.NewStream(st)
	if err := ctrl.Send(proto.Msg{T: proto.THello, Agent: name, OS: "linux", Version: "test"}); err != nil {
		t.Fatal(err)
	}
	var rules proto.Msg
	if err := ctrl.Recv(&rules); err != nil || rules.T != proto.TRules {
		t.Fatalf("rules bekleniyordu: %+v %v", rules, err)
	}
	ctrl.Send(proto.Msg{T: proto.TServices, Items: services})
	go func() {
		for {
			var m proto.Msg
			if err := ctrl.Recv(&m); err != nil {
				return
			}
			if m.T == proto.TProbe && reply != nil {
				ctrl.Send(reply(m.Target))
			}
		}
	}()
	// wait until the hub has recorded the services
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ac.mu.Lock()
		n := len(ac.services)
		ac.mu.Unlock()
		if n == len(services) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("servis listesi hub'a ulaşmadı")
}

func TestProbeAPI(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	fakeAgent(t, h, "w1", []proto.Service{{Addr: "0.0.0.0:22", Process: "sshd"}}, func(target string) proto.Msg {
		if target != "127.0.0.1:22" {
			return proto.Msg{T: proto.TProbeResult, Target: target, Msg: "beklenmeyen hedef " + target}
		}
		return proto.Msg{T: proto.TProbeResult, Target: target, Kind: "ssh", Detail: "OpenSSH 9.2"}
	})
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	code, out := c.do("POST", "/api/v1/agents/w1/probe", map[string]string{"addr": "0.0.0.0:22"})
	if code != 200 || out["kind"] != "ssh" || out["detail"] != "OpenSSH 9.2" {
		t.Fatalf("tanıma yanıtı: %d %v", code, out)
	}
	if !strings.Contains(logs.String(), "tanıma: w1 127.0.0.1:22 → ssh (OpenSSH 9.2)") {
		t.Fatalf("hub tanımayı loglamalı: %q", logs.String())
	}
	svc, found := firstService(h, "w1")
	if !found || svc.Kind != "ssh" || svc.Label != "OpenSSH 9.2" || !svc.Probed {
		t.Fatalf("servis kaydı tanıma sonucunu taşımalı: %+v", svc)
	}
	if code, _ := c.do("POST", "/api/v1/agents/w1/probe", map[string]string{"addr": "127.0.0.1:9"}); code != 400 {
		t.Fatalf("listede olmayan port 400 olmalı: %d", code)
	}
	if code, _ := c.do("POST", "/api/v1/agents/yok/probe", map[string]string{"addr": "127.0.0.1:22"}); code != 409 {
		t.Fatalf("çevrimdışı ajan 409 olmalı: %d", code)
	}
}

func TestProbeAPITimeout(t *testing.T) {
	h := newTestHub(t, Config{})
	h.probeTimeout = 300 * time.Millisecond
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	fakeAgent(t, h, "w1", []proto.Service{{Addr: "127.0.0.1:22"}}, nil) // never answers
	code, out := c.do("POST", "/api/v1/agents/w1/probe", map[string]string{"addr": "127.0.0.1:22"})
	if code != 504 {
		t.Fatalf("yanıtsız ajan 504 olmalı: %d %v", code, out)
	}
}

func TestAgentsListIsClassified(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	fakeAgent(t, h, "w1", []proto.Service{{Addr: "0.0.0.0:22", Process: "sshd"}}, nil)
	svc, found := firstService(h, "w1")
	if !found || svc.Kind != "ssh" || svc.Label != "SSH" || svc.Probed {
		t.Fatalf("pasif sınıflandırma listede olmalı: %v %+v", found, svc)
	}
}

// firstService is the first service of the named agent as the panel sees it.
func firstService(h *Hub, name string) (proto.Service, bool) {
	var recs []AgentRecord
	h.store.View(func(st *State) { recs = st.Agents })
	for _, a := range h.reg.Infos(recs, h.cfg.LocalAgent) {
		if a.Name == name && len(a.Services) > 0 {
			return a.Services[0], true
		}
	}
	return proto.Service{}, false
}

// Behind a trusted reverse proxy every request arrives from 127.0.0.1; the
// loopback-only health endpoint must judge the real client address.
func TestHealthDeniedBehindProxyForRemoteClient(t *testing.T) {
	h := newTestHub(t, Config{TrustedProxy: "127.0.0.1"})
	c := newTestClient(t, h)
	req, _ := http.NewRequest("GET", c.srv.URL+"/api/v1/health", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	resp, err := c.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		t.Fatalf("vekil arkasında uzak istemciye health açık olmamalı: %d", resp.StatusCode)
	}
	req, _ = http.NewRequest("GET", c.srv.URL+"/api/v1/health", nil) // no XFF: genuinely local
	resp, err = c.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("yerel istemciye health açık olmalı: %d", resp.StatusCode)
	}
}

// Denetle: the hub sends one TScan and answers with the agent's report.
func TestScanAPI(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	p1, p2 := net.Pipe()
	srv, _ := yamux.Server(p1, yamuxConfig())
	cli, _ := yamux.Client(p2, yamuxConfig())
	t.Cleanup(func() { cli.Close(); srv.Close() })
	ac := &AgentConn{Name: "w1", sess: srv, connectedAt: time.Now(), lastSeen: time.Now()}
	h.reg.Set(ac)
	go h.serveSession(ac)
	st, err := cli.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	ctrl := proto.NewStream(st)
	ctrl.Send(proto.Msg{T: proto.THello, Agent: "w1", OS: "linux", Version: "test"})
	answer := true
	go func() {
		for {
			var m proto.Msg
			if err := ctrl.Recv(&m); err != nil {
				return
			}
			if m.T == proto.TScan && answer {
				ctrl.Send(proto.Msg{T: proto.TServices, Items: []proto.Service{{Addr: "0.0.0.0:22"}}})
			}
		}
	}()
	if _, out := c.do("GET", "/api/v1/agents", nil); strings.Contains(fmt.Sprint(out), "scanned_at") {
		t.Fatalf("istek olmadan tarama görünmemeli: %v", out)
	}
	code, out := c.do("POST", "/api/v1/agents/w1/scan", nil)
	if code != 200 || out["scanned_at"] == nil || len(out["services"].([]any)) != 1 {
		t.Fatalf("denetle yanıtı: %d %v", code, out)
	}
	if code, _ := c.do("POST", "/api/v1/agents/yok/scan", nil); code != 409 {
		t.Fatalf("çevrimdışı ajan 409 olmalı: %d", code)
	}
	answer = false // an old agent ignores TScan
	h.scanTimeout = 200 * time.Millisecond
	if code, _ := c.do("POST", "/api/v1/agents/w1/scan", nil); code != 504 {
		t.Fatalf("yanıtsız ajan 504 olmalı: %d", code)
	}
}
