package hub

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

// connectAgent is a fake agent that records every control message it gets
// and acknowledges hub_addrs like the real agent does.
func connectAgent(t *testing.T, h *Hub, name, via string) <-chan proto.Msg {
	t.Helper()
	p1, p2 := net.Pipe()
	srv, _ := yamux.Server(p1, yamuxConfig())
	cli, _ := yamux.Client(p2, yamuxConfig())
	t.Cleanup(func() { cli.Close(); srv.Close() })
	ac := &AgentConn{Name: name, sess: srv, connectedAt: time.Now(), lastSeen: time.Now()}
	h.reg.Set(ac)
	go h.serveSession(ac)
	st, err := cli.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	ctrl := proto.NewStream(st)
	if err := ctrl.Send(proto.Msg{T: proto.THello, Agent: name, OS: "linux", Version: "test", Via: via}); err != nil {
		t.Fatal(err)
	}
	got := make(chan proto.Msg, 32)
	go func() {
		for {
			var m proto.Msg
			if err := ctrl.Recv(&m); err != nil {
				return
			}
			if m.T == proto.THubAddrs {
				ctrl.Send(proto.Msg{T: proto.THubAddrsOK})
			}
			got <- m
		}
	}()
	return got
}

func expectMsg(t *testing.T, ch <-chan proto.Msg, typ string, d time.Duration) proto.Msg {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case m := <-ch:
			if m.T == typ {
				return m
			}
		case <-deadline:
			t.Fatalf("%s mesajı %v içinde gelmedi", typ, d)
		}
	}
}

func agentInfo(h *Hub, name string) AgentInfo {
	var recs []AgentRecord
	h.store.View(func(st *State) { recs = st.Agents })
	for _, a := range h.reg.Infos(recs, h.cfg.LocalAgent) {
		if a.Name == name {
			return a
		}
	}
	return AgentInfo{}
}

func TestHubAddrsAPIFillsFingerprint(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, out := c.do("PUT", "/api/v1/hub-addrs", map[string]any{"addrs": []map[string]string{{"url": "wss://10.0.0.1:443"}, {"url": "wss://tx.example.com:443"}}})
	if code != 200 {
		t.Fatalf("PUT: %d %v", code, out)
	}
	addrs := out["addrs"].([]any)
	if len(addrs) != 2 || addrs[0].(map[string]any)["fingerprint"] != h.fp || addrs[1].(map[string]any)["fingerprint"] != nil {
		t.Fatalf("IP için hub parmak izi dolmalı, alan adı boş kalmalı: %v", addrs)
	}
	b, _ := os.ReadFile(filepath.Join(h.cfg.DataDir, "state.json"))
	var st State
	json.Unmarshal(b, &st)
	if len(st.HubAddrs) != 2 || st.HubAddrs[0].Fingerprint != h.fp {
		t.Fatalf("state.json kaydı: %+v", st.HubAddrs)
	}
	if code, _ := c.do("PUT", "/api/v1/hub-addrs", map[string]any{"addrs": []map[string]string{{"url": "ws://10.0.0.1:443"}}}); code != 400 {
		t.Fatalf("ws:// 400 olmalı: %d", code)
	}
	if code, out := c.do("GET", "/api/v1/hub-addrs", nil); code != 200 || len(out["addrs"].([]any)) != 2 {
		t.Fatalf("GET: %d %v", code, out)
	}
}

func TestHubAddrsBroadcastAndAck(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w2"})
	got := connectAgent(t, h, "w1", "wss://hub.test:443")
	expectMsg(t, got, proto.TRules, 2*time.Second)
	code, out := c.do("PUT", "/api/v1/hub-addrs", map[string]any{"addrs": []map[string]string{{"url": "wss://tx.example.com:443"}}})
	if code != 200 || out["sent"] != float64(1) || out["online"] != float64(1) {
		t.Fatalf("yayın sayısı: %d %v", code, out)
	}
	expectMsg(t, got, proto.THubAddrs, 2*time.Second)
	deadline := time.Now().Add(2 * time.Second)
	for !agentInfo(h, "w1").AddrsAcked && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	info := agentInfo(h, "w1")
	if !info.AddrsAcked || info.Via != "wss://hub.test:443" {
		t.Fatalf("ack ve via: %+v", info)
	}
	// an agent connecting later gets the list right after the rules
	got2 := connectAgent(t, h, "w2", "")
	expectMsg(t, got2, proto.TRules, 2*time.Second)
	if m := expectMsg(t, got2, proto.THubAddrs, 2*time.Second); len(m.HubAddrs) != 1 {
		t.Fatalf("yeni bağlanan ajan listeyi almalı: %+v", m)
	}
}

var tokenRe = regexp.MustCompile(`/migrate/([A-Za-z0-9_-]+)`)

func TestMigrationReadyPushesAddrs(t *testing.T) {
	h := newTestHub(t, Config{}) // PublicURL wss://hub.test:443 → domain hub.test
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	got := connectAgent(t, h, "w1", "wss://hub.test:443")
	expectMsg(t, got, proto.TRules, 2*time.Second)
	code, out := c.do("POST", "/api/v1/migrate/start", map[string]any{"host": "10.9.9.9", "port": 443, "mode": "direct"})
	if code != 201 {
		t.Fatalf("start: %d %v", code, out)
	}
	tok := tokenRe.FindStringSubmatch(out["command"].(string))[1]
	if st, _, _ := getRaw(t, c, "/migrate/"+tok+"/bundle"); st != 200 {
		t.Fatalf("bundle: %d", st)
	}
	code, _ = c.do("POST", "/migrate/"+tok+"/report", map[string]any{"phase": "ready", "version": "x", "agents_registered": 1, "rules": 0, "agents_online": 0})
	if code != 200 && code != 204 {
		t.Fatalf("report: %d", code)
	}
	m := expectMsg(t, got, proto.THubAddrs, 2*time.Second)
	if len(m.HubAddrs) != 2 || m.HubAddrs[0].URL != "wss://hub.test:443" || m.HubAddrs[1].URL != "wss://10.9.9.9:443" || m.HubAddrs[1].Fingerprint != h.fp {
		t.Fatalf("taşıma listesi: %+v", m.HubAddrs)
	}
	deadline := time.Now().Add(2 * time.Second)
	var st map[string]any
	for time.Now().Before(deadline) {
		_, st = c.do("GET", "/api/v1/migrate/status", nil)
		if st["addrs_acked"] == float64(1) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st["addrs_sent"] != float64(1) || st["addrs_acked"] != float64(1) || st["agents_online"] != float64(1) {
		t.Fatalf("durum sayaçları: %v", st)
	}
	c.do("POST", "/api/v1/migrate/cancel", nil)
}

// Review finding: in proxy mode the new hub listens on loopback behind a
// proxy; an IP entry would be dead, so only the domain is pushed.
func TestMigrationProxyModePushesDomainOnly(t *testing.T) {
	h := newTestHub(t, Config{})
	rec := &migrationRecord{Target: "10.9.9.9", Port: 8443, Mode: "proxy"}
	addrs := h.migrationAddrs(rec)
	if len(addrs) != 1 || addrs[0].URL != "wss://hub.test:443" {
		t.Fatalf("vekil modunda yalnız alan adı: %+v", addrs)
	}
	rec.Mode = "direct"
	if addrs := h.migrationAddrs(rec); len(addrs) != 2 || addrs[1].URL != "wss://10.9.9.9:8443" {
		t.Fatalf("doğrudan modda IP de olmalı: %+v", addrs)
	}
}

// Review finding: cancelling a migration must take the pushed list back.
func TestMigrationCancelRepushes(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	got := connectAgent(t, h, "w1", "")
	expectMsg(t, got, proto.TRules, 2*time.Second)
	_, out := c.do("POST", "/api/v1/migrate/start", map[string]any{"host": "10.9.9.9", "port": 443, "mode": "direct"})
	tok := tokenRe.FindStringSubmatch(out["command"].(string))[1]
	getRaw(t, c, "/migrate/"+tok+"/bundle")
	c.do("POST", "/migrate/"+tok+"/report", map[string]any{"phase": "ready", "version": "x", "agents_registered": 1, "rules": 0, "agents_online": 0})
	if m := expectMsg(t, got, proto.THubAddrs, 2*time.Second); len(m.HubAddrs) != 2 {
		t.Fatalf("önce taşıma listesi: %+v", m.HubAddrs)
	}
	if code, _ := c.do("POST", "/api/v1/migrate/cancel", nil); code != 204 && code != 200 {
		t.Fatalf("cancel: %d", code)
	}
	if m := expectMsg(t, got, proto.THubAddrs, 2*time.Second); len(m.HubAddrs) != 0 {
		t.Fatalf("iptal sonrası kayıtlı (boş) liste gönderilmeli: %+v", m.HubAddrs)
	}
}

// A bare IP or host name is what people type; the hub completes it.
func TestHubAddrsAcceptsBareHost(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, out := c.do("PUT", "/api/v1/hub-addrs", map[string]any{"addrs": []map[string]string{{"url": "203.0.113.7"}, {"url": "tx.example.com:8443"}, {"url": "wss://10.0.0.1"}, {"url": " https://x.example.com "}}})
	if code != 200 {
		t.Fatalf("PUT: %d %v", code, out)
	}
	addrs := out["addrs"].([]any)
	want := []string{"wss://203.0.113.7:443", "wss://tx.example.com:8443", "wss://10.0.0.1:443", "wss://x.example.com:443"}
	for i, w := range want {
		if addrs[i].(map[string]any)["url"] != w {
			t.Fatalf("%d: %v, want %s", i, addrs[i], w)
		}
	}
	if addrs[0].(map[string]any)["fingerprint"] != h.fp {
		t.Fatalf("çıplak IP'ye hub parmak izi yazılmalı: %v", addrs[0])
	}
	if code, _ := c.do("PUT", "/api/v1/hub-addrs", map[string]any{"addrs": []map[string]string{{"url": "ws://10.0.0.1:443"}}}); code != 400 {
		t.Fatalf("ws:// hâlâ 400 olmalı: %d", code)
	}
	if code, _ := c.do("PUT", "/api/v1/hub-addrs", map[string]any{"addrs": []map[string]string{{"url": "bu bir adres değil"}}}); code != 400 {
		t.Fatalf("boşluklu metin 400 olmalı: %d", code)
	}
}
