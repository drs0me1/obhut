package hub

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// With the panel on its own listener, the agent-facing handler serves only what
// agents and install/migration scripts need; the panel, login and management
// API are not there at all (404, not 401).
func TestAgentRoutesExposeNoPanel(t *testing.T) {
	dist := filepath.Join(t.TempDir(), "dist")
	os.MkdirAll(dist, 0o755)
	os.WriteFile(filepath.Join(dist, "SHA256SUMS"), []byte("00  transmitter-linux-amd64\n"), 0o644)
	h := newTestHub(t, Config{DistDir: dist})
	srv := httptest.NewServer(h.agentRoutes())
	defer srv.Close()
	sid := h.sessions.New()
	get := func(method, path string, withSession bool) int {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader("{}"))
		req.Header.Set("X-Requested-With", "transmitter")
		if withSession {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: sid})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, c := range []struct {
		method, path string
		session      bool
	}{{"GET", "/", false}, {"GET", "/app.js", false}, {"POST", "/api/v1/login", false}, {"GET", "/api/v1/me", false},
		{"GET", "/api/v1/status", true}, {"GET", "/api/v1/agents", true}, {"POST", "/api/v1/rules", true}, {"GET", "/api/v1/hub-addrs", true}} {
		if code := get(c.method, c.path, c.session); code != http.StatusNotFound {
			t.Errorf("%s %s ajan ucunda 404 olmalı, %d", c.method, c.path, code)
		}
	}
	if code := get("GET", "/dl/SHA256SUMS", false); code != http.StatusOK {
		t.Errorf("/dl ajan ucunda sunulmalı, %d", code)
	}
	if code := get("GET", "/api/v1/agent/connect", false); code == http.StatusNotFound {
		t.Errorf("ajan bağlantı ucu ajan ucunda olmalı (404 olmamalı)")
	}
	if code := get("GET", "/install/nocode", false); code != http.StatusNotFound {
		t.Errorf("geçersiz kurulum kodu 404 vermeli, %d", code)
	}
	// The panel handler still has everything.
	panel := httptest.NewServer(h.routes())
	defer panel.Close()
	resp, _ := http.Get(panel.URL + "/")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("panel ucunda / %d", resp.StatusCode)
	}
}

// Status tells the panel where it lives when it is split from the agent port.
func TestStatusReportsPanelListen(t *testing.T) {
	h := newTestHub(t, Config{PanelListen: "127.0.0.1:8444"})
	c := newTestClient(t, h)
	code, st := c.do("GET", "/api/v1/status", nil)
	if code != 200 || st["panel_listen"] != "127.0.0.1:8444" {
		t.Fatalf("status panel_listen: %d %v", code, st["panel_listen"])
	}
	h2 := newTestHub(t, Config{})
	_, st2 := newTestClient(t, h2).do("GET", "/api/v1/status", nil)
	if v, ok := st2["panel_listen"]; ok && v != "" {
		t.Fatalf("tek dinleyicide panel_listen boş olmalı: %v", v)
	}
}
