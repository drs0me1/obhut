package hub

import (
	"context"
	"crypto/tls"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// Run with PanelListen set brings up two listeners: the panel only on the panel
// port, the agent-facing subset on the public port; plain HTTP is 404 on the
// public port and a redirect on the panel port.
func TestRunSplitsPanelFromAgentPort(t *testing.T) {
	dir := t.TempDir()
	h, err := New(Config{Listen: "127.0.0.1:0", PanelListen: "127.0.0.1:0", DataDir: dir, DistDir: dir,
		AdminPassword: "test-pass-123", PublicURL: "wss://hub.test:443", PublicIPURL: ""})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx) }()
	select {
	case <-h.Ready():
	case err := <-done:
		t.Fatalf("Run erken bitti: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("Run 10 sn içinde hazır olmadı")
	}
	agentPort, panelPort := h.Ports()
	if agentPort == 0 || panelPort == 0 || agentPort == panelPort {
		t.Fatalf("portlar: ajan %d panel %d", agentPort, panelPort)
	}
	tlsClient := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	noRedirect := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(c *http.Client, url string) (int, string) {
		resp, err := c.Get(url)
		if err != nil {
			t.Fatalf("%s: %v", url, err)
		}
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location")
	}
	ap, pp := strconv.Itoa(agentPort), strconv.Itoa(panelPort)
	if code, _ := get(tlsClient, "https://127.0.0.1:"+pp+"/"); code != 200 {
		t.Errorf("panel portunda / → %d", code)
	}
	if code, _ := get(tlsClient, "https://127.0.0.1:"+ap+"/"); code != 404 {
		t.Errorf("ajan portunda / → %d, 404 bekleniyordu", code)
	}
	if code, _ := get(tlsClient, "https://127.0.0.1:"+ap+"/api/v1/health"); code != 200 {
		t.Errorf("ajan portunda sağlık → %d", code)
	}
	if code, loc := get(noRedirect, "http://127.0.0.1:"+ap+"/"); code != 404 || loc != "" {
		t.Errorf("ajan portunda düz HTTP → %d %q, 404 bekleniyordu", code, loc)
	}
	if code, loc := get(noRedirect, "http://127.0.0.1:"+pp+"/x"); code != 308 || loc != "https://127.0.0.1:"+pp+"/x" {
		t.Errorf("panel portunda düz HTTP → %d %q", code, loc)
	}
	// Drop pooled client connections first: Run's graceful shutdown waits up to
	// 5 s for connections that have not sent a request yet, and under load a
	// pooled one can sit in that state. The wait below must exceed that grace.
	tlsClient.CloseIdleConnections()
	noRedirect.CloseIdleConnections()
	cancel()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("Run iptal sonrası 8 sn içinde dönmedi (kapanış süresi 5 sn)")
	}
}
