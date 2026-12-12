package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseEnvFile(t *testing.T) {
	// BOM + CRLF: what PowerShell 5.1's Set-Content -Encoding UTF8 produces.
	in := "\xef\xbb\xbfTRANSMITTER_HUB_URL=wss://hub.test:443\r\n# yorum\r\n\r\nTRANSMITTER_AGENT_NAME='w1'\r\nTRANSMITTER_TOKEN=\"abc=def\"\r\nTRANSMITTER_HUB_FINGERPRINT=\r\n"
	m, err := ParseEnvFile(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"TRANSMITTER_HUB_URL":         "wss://hub.test:443",
		"TRANSMITTER_AGENT_NAME":      "w1",
		"TRANSMITTER_TOKEN":           "abc=def",
		"TRANSMITTER_HUB_FINGERPRINT": "",
	}
	if len(m) != len(want) {
		t.Fatalf("%d anahtar bekleniyordu, %d var: %v", len(want), len(m), m)
	}
	for k, v := range want {
		got, ok := m[k]
		if !ok || got != v {
			t.Errorf("%s: %q (var=%v), beklenen %q", k, got, ok, v)
		}
	}
}

func TestParseEnvFileBadLine(t *testing.T) {
	_, err := ParseEnvFile(strings.NewReader("TRANSMITTER_HUB_URL=x\nFOO\n"))
	if err == nil || !strings.Contains(err.Error(), "satır 2") {
		t.Fatalf("satır 2 hatası bekleniyordu: %v", err)
	}
}

func TestApplyEnvFile(t *testing.T) {
	t.Setenv("TRANSMITTER_TEST_X", "eski")
	p := filepath.Join(t.TempDir(), "agent.env")
	os.WriteFile(p, []byte("TRANSMITTER_TEST_X=yeni\n"), 0o600)
	if err := ApplyEnvFile(p); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TRANSMITTER_TEST_X"); got != "yeni" {
		t.Fatalf("dosya ortamı geçersiz kılmalı: %q", got)
	}
	if err := ApplyEnvFile(filepath.Join(t.TempDir(), "yok.env")); err == nil {
		t.Fatal("olmayan dosya için hata bekleniyordu")
	}
}
