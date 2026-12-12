package agent

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// listenWith starts a loopback listener whose handler gets each connection.
func listenWith(t *testing.T, handler func(net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handler(c)
		}
	}()
	return ln.Addr().String()
}

func TestProbeSSHBanner(t *testing.T) {
	addr := listenWith(t, func(c net.Conn) {
		c.Write([]byte("SSH-2.0-OpenSSH_9.2p1 Debian-2\r\n"))
		time.Sleep(100 * time.Millisecond)
		c.Close()
	})
	kind, detail, err := probe(context.Background(), addr)
	if err != nil || kind != "ssh" || !strings.Contains(detail, "OpenSSH_9.2") {
		t.Fatalf("ssh: %q %q %v", kind, detail, err)
	}
}

func TestProbeHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "Grafana/11.0")
		w.Write([]byte("<html><head><title>Grafana</title></head></html>"))
	}))
	t.Cleanup(srv.Close)
	kind, detail, err := probe(context.Background(), strings.TrimPrefix(srv.URL, "http://"))
	if err != nil || kind != "http" || !strings.Contains(detail, "Grafana") {
		t.Fatalf("http: %q %q %v", kind, detail, err)
	}
}

func TestProbeTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	t.Cleanup(srv.Close)
	kind, detail, err := probe(context.Background(), strings.TrimPrefix(srv.URL, "https://"))
	if err != nil || kind != "https" || detail == "" {
		t.Fatalf("tls: %q %q %v", kind, detail, err)
	}
	_ = tls.VersionTLS12
}

func TestProbeRedis(t *testing.T) {
	addr := listenWith(t, func(c net.Conn) {
		buf := make([]byte, 64)
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _ := c.Read(buf)
		if strings.Contains(string(buf[:n]), "PING") {
			c.Write([]byte("+PONG\r\n"))
		}
		time.Sleep(100 * time.Millisecond)
		c.Close()
	})
	kind, detail, err := probe(context.Background(), addr)
	if err != nil || kind != "db" || !strings.Contains(detail, "Redis") {
		t.Fatalf("redis: %q %q %v", kind, detail, err)
	}
}

func TestProbeSilentIsUnknownWithinBudget(t *testing.T) {
	addr := listenWith(t, func(c net.Conn) { time.Sleep(5 * time.Second); c.Close() })
	start := time.Now()
	kind, _, err := probe(context.Background(), addr)
	if err != nil || kind != "other" {
		t.Fatalf("sessiz port: %q %v", kind, err)
	}
	if time.Since(start) > 3500*time.Millisecond {
		t.Fatalf("bütçe aşıldı: %v", time.Since(start))
	}
}

func TestProbeRejectsNonLoopback(t *testing.T) {
	for _, a := range []string{"192.168.1.5:22", "example.com:80", "[fe80::1]:22"} {
		if _, _, err := probe(context.Background(), a); err == nil {
			t.Fatalf("%s loopback dışı: hata bekleniyordu", a)
		}
	}
	if _, _, err := probe(context.Background(), "127.0.0.1:1"); err == nil {
		t.Fatal("kapalı port: bağlantı hatası bekleniyordu")
	}
}
