package hub

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Run serves agents over TLS on Listen and the management API only on the
// Unix socket (mode 0600): the agents' port answers 404 to management paths.
func TestRunServesManagementOnlyOnTheSocket(t *testing.T) {
	// A short folder: a Unix socket path has a small length limit (104 bytes on macOS).
	dir, err := os.MkdirTemp("", "tx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "y.sock")
	h := newTestHub(t, Config{ManageSocket: sock})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx) }()
	defer func() { cancel(); <-done }()
	select {
	case <-h.Ready():
	case err := <-done:
		t.Fatalf("hub açılmadı: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("hub açılmadı")
	}
	if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("soket 0600 olmalı: %v %v", fi, err)
	}
	unix := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}, Timeout: 5 * time.Second}
	resp, err := unix.Get("http://tunel/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if resp.StatusCode != 200 || st["hub_url"] != "wss://hub.test:443" {
		t.Fatalf("soketten durum: %d %v", resp.StatusCode, st)
	}
	agents := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, Timeout: 5 * time.Second}
	for _, path := range []string{"/api/v1/status", "/api/v1/agents", "/"} {
		resp, err := agents.Get("https://127.0.0.1:" + strconv.Itoa(h.Port()) + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Fatalf("ajan ucunda %s 404 olmalı: %d", path, resp.StatusCode)
		}
	}
}
