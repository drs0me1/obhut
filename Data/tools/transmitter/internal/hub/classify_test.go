package hub

import (
	"testing"

	"github.com/drs0me1/transmitter/internal/proto"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		svc        proto.Service
		kind, name string
	}{
		{proto.Service{Addr: "127.0.0.1:22", Process: "sshd"}, "ssh", "SSH"},
		{proto.Service{Addr: "0.0.0.0:2222"}, "ssh", "SSH"},
		{proto.Service{Addr: "[::]:80", Process: "nginx"}, "http", "Web (nginx)"},
		{proto.Service{Addr: "0.0.0.0:443", Process: "caddy"}, "https", "Web (Caddy)"},
		{proto.Service{Addr: "127.0.0.1:8080"}, "http", "Web"},
		{proto.Service{Addr: "127.0.0.1:5432", Process: "postgres"}, "db", "PostgreSQL"},
		{proto.Service{Addr: "127.0.0.1:3306"}, "db", "MySQL"},
		{proto.Service{Addr: "127.0.0.1:6379", Process: "redis-server"}, "db", "Redis"},
		{proto.Service{Addr: "0.0.0.0:5900", Process: "Xvnc"}, "vnc", "VNC"},
		{proto.Service{Addr: "0.0.0.0:3389"}, "rdp", "RDP"},
		{proto.Service{Addr: "127.0.0.1:631", Process: "cupsd"}, "printer", "Yazıcı (CUPS)"},
		{proto.Service{Addr: "0.0.0.0:25"}, "mail", "SMTP"},
		{proto.Service{Addr: "172.17.0.2:5432", Container: "pg", Process: "postgres:16"}, "db", "PostgreSQL"},
		{proto.Service{Addr: "172.17.0.3:3000", Container: "graf", Process: "grafana/grafana:11"}, "http", "Grafana"},
		{proto.Service{Addr: "127.0.0.1:41053", Process: "tailscaled"}, "other", "tailscaled"},
		{proto.Service{Addr: "127.0.0.1:51392"}, "other", ""},
		// process name beats the port table
		{proto.Service{Addr: "127.0.0.1:8080", Process: "sshd"}, "ssh", "SSH"},
	}
	for _, c := range cases {
		kind, name := classify(c.svc)
		if kind != c.kind || name != c.name {
			t.Errorf("%+v: got %q/%q, want %q/%q", c.svc, kind, name, c.kind, c.name)
		}
	}
}

func TestClassifyServicesFillsFields(t *testing.T) {
	in := []proto.Service{{Addr: "127.0.0.1:22", Process: "sshd"}, {Addr: "127.0.0.1:22", Process: "sshd", Kind: "ssh", Label: "OpenSSH 9.2 (tanındı)", Probed: true}}
	out := classifyServices(in)
	if out[0].Kind != "ssh" || out[0].Label != "SSH" || out[0].Probed {
		t.Fatalf("pasif sınıflandırma doldurmalı: %+v", out[0])
	}
	if out[1].Label != "OpenSSH 9.2 (tanındı)" || !out[1].Probed {
		t.Fatalf("tanınmış kayıt korunmalı: %+v", out[1])
	}
}
