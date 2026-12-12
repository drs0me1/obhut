package hub

import (
	"strings"
	"testing"
	"time"
)

func TestWarning(t *testing.T) {
	lvl, _ := warning(0, false, time.Time{}, 0, "wss://1.2.3.4:443", false, "", 8443)
	if lvl != "info" {
		t.Fatalf("no agents -> info, got %q", lvl)
	}
	// Address derived from the public IP: the hub listens at home, so the
	// warning explains the router mapping.
	lvl, txt := warning(1, false, time.Time{}, 0, "wss://1.2.3.4:443", false, "192.168.1.5", 8443)
	if lvl != "error" || !strings.Contains(txt, "192.168.1.5:8443") || !strings.Contains(txt, "wss://1.2.3.4:443") {
		t.Fatalf("never connected -> error with router hints, got %q %q", lvl, txt)
	}
	// Address configured (hub on a VPS / behind a proxy): no router talk.
	lvl, txt = warning(1, false, time.Time{}, 0, "wss://tx.example.com:443", true, "10.0.0.2", 8443)
	if lvl != "error" || !strings.Contains(txt, "wss://tx.example.com:443") || strings.Contains(txt, "Yönlendirici") || strings.Contains(txt, "10.0.0.2") {
		t.Fatalf("configured address -> error without router hints, got %q %q", lvl, txt)
	}
	lvl, txt = warning(1, true, time.Now(), 0, "wss://1.2.3.4:443", false, "", 8443)
	if lvl != "warn" || !strings.Contains(txt, "Ev IP") {
		t.Fatalf("was connected before (home hub) -> warn about home IP, got %q %q", lvl, txt)
	}
	lvl, txt = warning(1, true, time.Now(), 0, "wss://tx.example.com:443", true, "", 8443)
	if lvl != "warn" || strings.Contains(txt, "Ev IP") {
		t.Fatalf("was connected before (configured) -> warn without home IP talk, got %q %q", lvl, txt)
	}
	lvl, _ = warning(1, true, time.Now(), 1, "wss://1.2.3.4:443", false, "", 8443)
	if lvl != "" {
		t.Fatalf("online -> no warning, got %q", lvl)
	}
}

func TestHubURL(t *testing.T) {
	h := &Hub{cfg: Config{PublicPort: 443}}
	if u, src := h.hubURL("1.2.3.4"); u != "wss://1.2.3.4:443" || src != "ip" {
		t.Fatalf("ip-derived: got %q %q", u, src)
	}
	if u, _ := h.hubURL(""); u != "wss://<ev-kamu-ip>:443" {
		t.Fatalf("unknown ip placeholder: got %q", u)
	}
	h = &Hub{cfg: Config{PublicPort: 443, PublicURL: "wss://tx.example.com:443/"}}
	if u, src := h.hubURL("1.2.3.4"); u != "wss://tx.example.com:443" || src != "config" {
		t.Fatalf("configured (trailing slash trimmed): got %q %q", u, src)
	}
}
