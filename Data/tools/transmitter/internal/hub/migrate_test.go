package hub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMigrationTokenLifecycle(t *testing.T) {
	now := time.Date(2026, 10, 25, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	m := newMigration(t.TempDir(), clock)
	if m.readOnly() {
		t.Fatal("başlangıçta salt-okunur olmamalı")
	}
	tok, rec, err := m.start("10.0.0.5", 443, "direct")
	if err != nil || rec.Phase != migIssued {
		t.Fatalf("start: %v %+v", err, rec)
	}
	if !m.readOnly() {
		t.Fatal("taşıma başlayınca salt-okunur olmalı")
	}
	if _, _, err := m.start("10.0.0.6", 443, "direct"); err == nil {
		t.Fatal("ikinci taşıma reddedilmeli")
	}
	if _, ok := m.lookup("yanlis", false); ok {
		t.Fatal("yanlış token kabul edildi")
	}
	if _, ok := m.lookup(tok, false); !ok {
		t.Fatal("geçerli token reddedildi")
	}
	if err := m.markBundle(3, 2); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.lookup(tok, false); ok {
		t.Fatal("paket indirildikten sonra token betik/paket için yanmalı")
	}
	if _, ok := m.lookup(tok, true); !ok {
		t.Fatal("paket sonrası rapor için token geçerli kalmalı")
	}
	if err := m.report(migrateReport{Phase: "ready", Version: "0.5.0", AgentsRegistered: 3, Rules: 2}); err != nil {
		t.Fatal(err)
	}
	st := m.status("hub.example")
	if st.Phase != migReady || st.CountsMatch == nil || !*st.CountsMatch || !strings.Contains(st.NextStep, "A kaydını 10.0.0.5") {
		t.Fatalf("ready durumu beklenmiyordu: %+v", st)
	}
	m.setDNS(dnsState{IPs: []string{"1.2.3.4"}})
	if m.status("hub.example").Phase != migReady {
		t.Fatal("DNS hedefe dönmeden moved olmamalı")
	}
	m.setDNS(dnsState{IPs: []string{"10.0.0.5"}})
	if m.status("hub.example").Phase != migMoved {
		t.Fatal("DNS hedefe dönünce moved olmalı")
	}
	// Reports stop being accepted after the window.
	now = now.Add(migReportTTL + time.Minute)
	if _, ok := m.lookup(tok, true); ok {
		t.Fatal("rapor penceresi kapanınca token reddedilmeli")
	}
	// A restart reloads the record from disk and stays read-only.
	m2 := newMigration(m.path[:len(m.path)-len("/migration.json")], clock)
	if !m2.readOnly() || m2.status("").Phase != migMoved {
		t.Fatalf("kayıt diskten yüklenmedi: %+v", m2.status(""))
	}
	if err := m2.cancel(); err != nil || m2.readOnly() {
		t.Fatal("iptal salt-okunur modu kaldırmalı")
	}
	if _, err := os.Stat(m2.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("iptal kaydı silmeli")
	}
}

func TestMigrationUnusedTokenExpires(t *testing.T) {
	now := time.Now()
	m := newMigration(t.TempDir(), func() time.Time { return now })
	tok, _, _ := m.start("10.0.0.5", 443, "proxy")
	now = now.Add(migTokenTTL + time.Second)
	if _, ok := m.lookup(tok, false); ok {
		t.Fatal("süresi dolan token kabul edildi")
	}
	if m.readOnly() {
		t.Fatal("kullanılmamış token süresi dolunca salt-okunur mod kalkmalı")
	}
}

func TestBundleContainsIdentity(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"admin":{}}`), 0o600)
	os.MkdirAll(filepath.Join(dir, "tls"), 0o700)
	os.WriteFile(filepath.Join(dir, "tls", "cert.pem"), []byte("CERT"), 0o600)
	os.WriteFile(filepath.Join(dir, "tls", "key.pem"), []byte("KEY"), 0o600)
	os.MkdirAll(filepath.Join(dir, "acme"), 0o700)
	os.WriteFile(filepath.Join(dir, "acme", "hub.example"), []byte("LE"), 0o600)
	os.WriteFile(filepath.Join(dir, "migration.json"), []byte("{}"), 0o600) // must NOT travel
	var buf bytes.Buffer
	if err := writeBundle(&buf, dir); err != nil {
		t.Fatal(err)
	}
	gz, _ := gzip.NewReader(&buf)
	tr := tar.NewReader(gz)
	got := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Mode != 0o600 {
			t.Errorf("%s: mod %o, 600 bekleniyordu", hdr.Name, hdr.Mode)
		}
		b, _ := io.ReadAll(tr)
		got[hdr.Name] = string(b)
	}
	for _, want := range []string{"state.json", "tls/cert.pem", "tls/key.pem", "acme/hub.example"} {
		if _, ok := got[want]; !ok {
			t.Errorf("pakette %s yok: %v", want, got)
		}
	}
	if _, ok := got["migration.json"]; ok {
		t.Error("migration.json pakete girmemeli")
	}
}

func TestHubSideChecks(t *testing.T) {
	resolve := func(_ context.Context, host string) ([]string, error) {
		if host == "hub.example" {
			return []string{"5.5.5.5"}, nil
		}
		return nil, errors.New("nxdomain")
	}
	dial := func(_ context.Context, addr string) error {
		if strings.HasSuffix(addr, ":22") {
			return nil
		}
		return errors.New("timeout")
	}
	checks := hubSideChecks(context.Background(), "10.0.0.5", 443, "hub.example", resolve, dial)
	byName := map[string]migrateCheck{}
	for _, c := range checks {
		byName[c.Name] = c
	}
	if c := byName["TCP 22"]; !c.OK || c.Detail != "açık" {
		t.Errorf("22 açık olmalı: %+v", c)
	}
	if c := byName["TCP 443"]; !c.OK || c.Hint == "" {
		t.Errorf("443 kapalı ama bilgilendirici (ok) ve ipucu olmalı: %+v", c)
	}
	if c := byName["Alan adı hub.example"]; !c.OK || !strings.Contains(c.Detail, "5.5.5.5") || !strings.Contains(c.Hint, "10.0.0.5") {
		t.Errorf("alan adı satırı: %+v", c)
	}
	bad := hubSideChecks(context.Background(), "yok.example", 443, "", resolve, dial)
	if len(bad) != 1 || bad[0].OK {
		t.Errorf("çözülemeyen hedef tek kırmızı satır olmalı: %+v", bad)
	}
}

func TestMigrateAPIFlow(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	// Baseline: an agent and a rule exist.
	if code, _ := c.do("POST", "/api/v1/agents", map[string]string{"name": "w1"}); code != 201 {
		t.Fatal("ajan oluşturulamadı")
	}
	code, out := c.do("POST", "/api/v1/migrate/start", map[string]any{"host": "10.0.0.9", "mode": "proxy"})
	if code != 201 {
		t.Fatalf("start: %d %v", code, out)
	}
	cmd, _ := out["command"].(string)
	if !strings.HasPrefix(cmd, "curl ") || !strings.Contains(cmd, "https://hub.test:443/migrate/") || !strings.HasSuffix(cmd, "| sh") {
		t.Fatalf("komut beklenmiyordu: %q", cmd)
	}
	token := strings.TrimSuffix(cmd[strings.LastIndex(cmd, "/migrate/")+len("/migrate/"):], " | sh")

	// Read-only: writes are refused with 423, reads still work.
	if code, _ := c.do("POST", "/api/v1/agents", map[string]string{"name": "w2"}); code != http.StatusLocked {
		t.Fatalf("salt-okunurken ajan eklenmesi 423 olmalı, %d", code)
	}
	if code, _ := c.do("POST", "/api/v1/rules", map[string]any{"listen_agent": "home", "listen": ":1", "target_agent": "w1", "target": "h:1", "enabled": true}); code != http.StatusLocked {
		t.Fatalf("salt-okunurken kural eklenmesi 423 olmalı, %d", code)
	}
	if code, st := c.do("GET", "/api/v1/status", nil); code != 200 || st["readonly"] != true {
		t.Fatalf("status readonly=true olmalı: %d %v", code, st["readonly"])
	}

	// Script is served with the token and target details.
	resp, err := c.srv.Client().Get(c.srv.URL + "/migrate/" + token)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "MODE='proxy'") || !strings.Contains(string(body), "TARGET='10.0.0.9'") || !strings.Contains(string(body), "/migrate/$TOKEN/bundle") {
		t.Fatalf("betik beklenmiyordu: %d %.200s", resp.StatusCode, body)
	}
	// Bundle downloads once.
	resp, _ = c.srv.Client().Get(c.srv.URL + "/migrate/" + token + "/bundle")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/gzip" {
		t.Fatalf("paket: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	resp, _ = c.srv.Client().Get(c.srv.URL + "/migrate/" + token + "/bundle")
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("ikinci paket indirmesi 404 olmalı, %d", resp.StatusCode)
	}
	// Report from the new hub with matching counts.
	req, _ := http.NewRequest("POST", c.srv.URL+"/migrate/"+token+"/report", strings.NewReader(`{"phase":"ready","version":"t","agents_registered":1,"rules":0,"agents_online":0}`))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = c.srv.Client().Do(req)
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatalf("rapor: %d", resp.StatusCode)
	}
	code, st := c.do("GET", "/api/v1/migrate/status", nil)
	if code != 200 || st["phase"] != migReady || st["counts_match"] != true {
		t.Fatalf("durum: %d %v", code, st)
	}
	// Cancel lifts read-only.
	if code, _ := c.do("POST", "/api/v1/migrate/cancel", nil); code != 204 {
		t.Fatal("iptal başarısız")
	}
	if code, _ := c.do("POST", "/api/v1/agents", map[string]string{"name": "w2"}); code != 201 {
		t.Fatalf("iptal sonrası yazma açılmalı, %d", code)
	}
}

func TestHealthOnlyLoopback(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	resp, err := c.srv.Client().Get(c.srv.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("loopback'ten health 200 olmalı: %d %s", resp.StatusCode, b)
	}
	if domainOf("wss://tx.example.com:443") != "tx.example.com" || domainOf("wss://1.2.3.4:443") != "" || domainOf("wss://<ev-kamu-ip>:443") != "" {
		t.Fatal("domainOf hatalı")
	}
}
