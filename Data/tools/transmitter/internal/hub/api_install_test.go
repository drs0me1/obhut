package hub

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

// newTestHub builds a hub without Run: state in a temp dir, a known admin
// password, TLS mode derived from cfg, fixed fingerprint/pin for self mode.
func newTestHub(t *testing.T, cfg Config) *Hub {
	t.Helper()
	if cfg.DataDir == "" {
		cfg.DataDir = t.TempDir()
	}
	if cfg.AdminPassword == "" {
		cfg.AdminPassword = "test-pass-123"
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = "wss://hub.test:443"
	}
	if cfg.DistDir == "" {
		cfg.DistDir = filepath.Join(t.TempDir(), "dist")
	}
	h, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.mode, err = selectTLSMode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.fp = "sha256:" + strings.Repeat("ab", 32)
	h.pin = "sha256//" + strings.Repeat("A", 43) + "="
	return h
}

type testClient struct {
	t   *testing.T
	srv *httptest.Server
	sid string
}

func newTestClient(t *testing.T, h *Hub) *testClient {
	t.Helper()
	srv := httptest.NewServer(h.routes())
	t.Cleanup(srv.Close)
	return &testClient{t: t, srv: srv, sid: h.sessions.New()}
}

func (c *testClient) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, c.srv.URL+path, &buf)
	req.Header.Set("X-Requested-With", "transmitter")
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: c.sid})
	resp, err := c.srv.Client().Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func installOf(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	inst, ok := out["install"].(map[string]any)
	if !ok {
		t.Fatalf("install alanı yok: %v", out)
	}
	return inst
}

func TestCreateAgentReturnsInstall(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, out := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	if code != 201 {
		t.Fatalf("201 bekleniyordu: %d %v", code, out)
	}
	inst := installOf(t, out)
	linux, _ := inst["linux"].(string)
	if !strings.Contains(linux, "--pinnedpubkey 'sha256//") || !strings.Contains(linux, "https://hub.test:443/install/"+inst["code"].(string)) || !strings.HasSuffix(linux, "| sh") {
		t.Fatalf("self modda linux komutu pin ve kod taşımalı: %q", linux)
	}
	if d, _ := inst["docker"].(string); !strings.Contains(d, "--env-file") || !strings.Contains(d, "/install/"+inst["code"].(string)+"/env") {
		t.Fatalf("docker komutu env dosyasını indirmeli: %q", d)
	}
	win, _ := inst["windows"].(string)
	pinHex := strings.ToUpper(strings.Repeat("ab", 32))
	if !strings.Contains(win, "Add-Type") || !strings.Contains(win, "https://hub.test:443/install/"+inst["code"].(string)+".ps1") || !strings.Contains(win, "'"+pinHex+"'") || strings.Contains(win, "irm ") || strings.Contains(win, "\n") {
		t.Fatalf("self modda windows komutu Add-Type önyüklemesi, pin ve .ps1 adresi taşımalı (tek satır): %q", win)
	}
	exp, err := time.Parse(time.RFC3339Nano, inst["expires_at"].(string))
	if err != nil || time.Until(exp) < 14*time.Minute || time.Until(exp) > 16*time.Minute {
		t.Fatalf("expires_at ≈ 15 dk olmalı: %v %v", inst["expires_at"], err)
	}
	if out["hub_url"] != "wss://hub.test:443" || out["fingerprint"] != h.fp {
		t.Fatalf("hub_url/fingerprint: %v", out)
	}
}

func TestCreateAgentInstallProxyMode(t *testing.T) {
	h := newTestHub(t, Config{TrustedProxy: "127.0.0.1"})
	c := newTestClient(t, h)
	_, out := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	inst := installOf(t, out)
	linux, _ := inst["linux"].(string)
	if strings.Contains(linux, "pinnedpubkey") || strings.Contains(linux, " -k") || !strings.HasPrefix(linux, "curl -fsSL https://hub.test:443/install/") {
		t.Fatalf("vekil modunda düz curl bekleniyordu: %q", linux)
	}
	if out["fingerprint"] != "" {
		t.Fatalf("vekil modunda parmak izi boş olmalı: %v", out["fingerprint"])
	}
	if win, _ := inst["windows"].(string); win != "irm https://hub.test:443/install/"+inst["code"].(string)+".ps1 | iex" {
		t.Fatalf("vekil modunda düz irm | iex bekleniyordu: %q", win)
	}
}

// Behind the proxy with no domain the agents dial the IP, where the proxy
// shows the hub's own certificate: the commands must pin it.
func TestCreateAgentInstallProxyModeIP(t *testing.T) {
	h := newTestHub(t, Config{TrustedProxy: "127.0.0.1", PublicURL: "wss://62.83.77.23:443"})
	c := newTestClient(t, h)
	_, out := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	inst := installOf(t, out)
	if linux, _ := inst["linux"].(string); !strings.Contains(linux, "--pinnedpubkey '"+h.pin+"'") || !strings.Contains(linux, "https://62.83.77.23:443/install/") {
		t.Fatalf("IP adresinde linux komutu pin taşımalı: %q", linux)
	}
	if out["fingerprint"] != h.fp || out["hub_url"] != "wss://62.83.77.23:443" {
		t.Fatalf("IP adresinde parmak izi verilmeli: %v", out)
	}
	if win, _ := inst["windows"].(string); !strings.Contains(win, "Add-Type") || strings.Contains(win, "irm ") {
		t.Fatalf("IP adresinde windows komutu pin önyüklemesi taşımalı: %q", win)
	}
}

// agentAuthOK runs the agent token check as the connect handler would.
func agentAuthOK(h *Hub, name, tok string) bool {
	req := httptest.NewRequest("GET", "/api/v1/agent/connect", nil)
	req.Header.Set("X-Agent-Name", name)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.RemoteAddr = "10.0.0.5:1234"
	_, _, ok := h.authenticateAgent(req)
	return ok
}

// Reinstall mints a new token but keeps the old one valid (15 min) until the
// new one is first used, so a live agent is not stranded before the operator
// has run the install command.
func TestReinstallKeepsOldTokenUntilNewOneConnects(t *testing.T) {
	h := newTestHub(t, Config{LocalAgent: "home"})
	c := newTestClient(t, h)
	_, out := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	t1 := out["token"].(string)
	code, out2 := c.do("POST", "/api/v1/agents/w1/install", nil)
	if code != 201 {
		t.Fatalf("201 bekleniyordu: %d %v", code, out2)
	}
	t2 := out2["token"].(string)
	if t1 == t2 {
		t.Fatal("token yenilenmeli")
	}
	var rec AgentRecord
	h.store.View(func(st *State) { rec = st.Agents[0] })
	if !TokenMatches(t2, rec.TokenHash) || !TokenMatches(t1, rec.PrevTokenHash) {
		t.Fatal("yeni token güncel, eski token önceki olarak saklanmalı")
	}
	if until := time.Until(rec.PrevTokenUntil); until < 14*time.Minute || until > 16*time.Minute {
		t.Fatalf("eski token 15 dk geçerli kalmalı, kalan %v", until)
	}
	if !agentAuthOK(h, "w1", t1) {
		t.Fatal("tolerans süresinde eski token kabul edilmeli (canlı ajan yeniden bağlanabilsin)")
	}
	if !agentAuthOK(h, "w1", t2) {
		t.Fatal("yeni token kabul edilmeli")
	}
	// The new token has now been used: the old one is retired at once.
	if agentAuthOK(h, "w1", t1) {
		t.Fatal("yeni token kullanıldıktan sonra eski token reddedilmeli")
	}
	h.store.View(func(st *State) { rec = st.Agents[0] })
	if rec.PrevTokenHash != "" || !rec.PrevTokenUntil.IsZero() {
		t.Fatalf("önceki token temizlenmeli: %+v", rec)
	}
	if _, ok := h.codes.Lookup(installOf(t, out2)["code"].(string)); !ok {
		t.Fatal("yeni kod geçerli olmalı")
	}
	if code, _ := c.do("POST", "/api/v1/agents/home/install", nil); code != 400 {
		t.Fatalf("yerleşik ajan için 400 bekleniyordu: %d", code)
	}
	if code, _ := c.do("POST", "/api/v1/agents/yok/install", nil); code != 404 {
		t.Fatalf("bilinmeyen ajan için 404 bekleniyordu: %d", code)
	}
}

// After the grace window the old token is rejected even if the new one was
// never used.
func TestReinstallOldTokenExpires(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	_, out := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	t1 := out["token"].(string)
	c.do("POST", "/api/v1/agents/w1/install", nil)
	h.store.Update(func(st *State) error { st.Agents[0].PrevTokenUntil = time.Now().Add(-time.Second); return nil })
	if agentAuthOK(h, "w1", t1) {
		t.Fatal("süresi dolan eski token reddedilmeli")
	}
}

// A second reinstall before the first new token was used keeps only the
// latest two: the token from before the first reinstall is gone.
func TestReinstallTwiceKeepsLatestTwo(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	_, out := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	t0 := out["token"].(string)
	_, o1 := c.do("POST", "/api/v1/agents/w1/install", nil)
	t1 := o1["token"].(string)
	_, o2 := c.do("POST", "/api/v1/agents/w1/install", nil)
	t2 := o2["token"].(string)
	if agentAuthOK(h, "w1", t0) || !agentAuthOK(h, "w1", t1) {
		t.Fatal("ikinci yeniden kurmada bir önceki token kalmalı, daha eskisi gitmeli")
	}
	if !agentAuthOK(h, "w1", t2) || agentAuthOK(h, "w1", t1) {
		t.Fatal("en yeni token kullanılınca önceki gitmeli")
	}
}

func TestStatusDistAvailable(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	_, st := c.do("GET", "/api/v1/status", nil)
	if st["dist_available"] != false || st["tls_mode"] != "self" || !strings.HasPrefix(st["spki_pin"].(string), "sha256//") {
		t.Fatalf("durum alanları: %v", st)
	}
	os.MkdirAll(h.cfg.DistDir, 0o755)
	os.WriteFile(filepath.Join(h.cfg.DistDir, "SHA256SUMS"), []byte("00  transmitter-linux-amd64\n"), 0o644)
	_, st = c.do("GET", "/api/v1/status", nil)
	if st["dist_available"] != true {
		t.Fatalf("SHA256SUMS yazılınca dist_available true olmalı: %v", st)
	}
}

// Review finding: a failed state write must not hand out a token the hub
// does not remember.
func TestReinstallStoreErrorIs500(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	_, out := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	t1 := out["token"].(string)
	if err := os.Chmod(h.cfg.DataDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(h.cfg.DataDir, 0o700) })
	code, _ := c.do("POST", "/api/v1/agents/w1/install", nil)
	if code != 500 {
		t.Fatalf("yazma hatasında 500 bekleniyordu: %d", code)
	}
	var hash string
	h.store.View(func(st *State) { hash = st.Agents[0].TokenHash })
	if !TokenMatches(t1, hash) {
		t.Fatal("yazma başarısızken eski token geçerli kalmalı")
	}
}

// Review finding: the reinstall must really close the live session.
func TestReinstallKeepsLiveSession(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"})
	p1, p2 := net.Pipe()
	t.Cleanup(func() { p1.Close(); p2.Close() })
	sess, err := yamux.Server(p1, yamuxConfig())
	if err != nil {
		t.Fatal(err)
	}
	h.reg.Set(&AgentConn{Name: "w1", sess: sess, connectedAt: time.Now(), lastSeen: time.Now()})
	if code, _ := c.do("POST", "/api/v1/agents/w1/install", nil); code != 201 {
		t.Fatalf("201 bekleniyordu: %d", code)
	}
	if sess.IsClosed() {
		t.Fatal("yeniden kurulum canlı oturumu kesmemeli; yeni ajan bağlanınca eskisi kapanır")
	}
	// The new install connecting under the same name replaces (closes) the old session.
	q1, q2 := net.Pipe()
	t.Cleanup(func() { q1.Close(); q2.Close() })
	sess2, _ := yamux.Server(q1, yamuxConfig())
	h.reg.Set(&AgentConn{Name: "w1", sess: sess2, connectedAt: time.Now(), lastSeen: time.Now()})
	if !sess.IsClosed() {
		t.Fatal("yeni oturum gelince eski oturum kapanmalı")
	}
}
