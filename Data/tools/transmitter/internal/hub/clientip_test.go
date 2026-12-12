package hub

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPTrustedProxy(t *testing.T) {
	h := &Hub{cfg: Config{TrustedProxy: "127.0.0.1"}}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:4000"
	r.Header.Set("X-Forwarded-For", "10.0.0.9, 203.0.113.7")
	if got := h.clientIP(r); got != "203.0.113.7" {
		t.Fatalf("vekil arkasında son X-Forwarded-For bekleniyordu, %q geldi", got)
	}
	r.RemoteAddr = "198.51.100.2:5000" // not the proxy: header must be ignored
	if got := h.clientIP(r); got != "198.51.100.2" {
		t.Fatalf("güvenilmeyen eşte başlık yok sayılmalı, %q geldi", got)
	}
	h2 := &Hub{}
	r.RemoteAddr = "127.0.0.1:4000"
	if got := h2.clientIP(r); got != "127.0.0.1" {
		t.Fatalf("vekil yapılandırılmamışken eş adresi bekleniyordu, %q geldi", got)
	}
}
