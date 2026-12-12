package hub

import (
	"net"
	"strconv"
	"strings"

	"github.com/drs0me1/transmitter/internal/proto"
)

// Passive classification: what a port most likely is, from the port number,
// the process name or the container image. Lives in the hub so the table
// can grow without reinstalling agents. An active probe (agent side)
// overrides it and is kept as long as the port stays listed.

type kindInfo struct{ kind, label string }

var portKinds = map[int]kindInfo{
	22: {"ssh", "SSH"}, 2222: {"ssh", "SSH"},
	80: {"http", "Web"}, 8080: {"http", "Web"}, 8000: {"http", "Web"}, 3000: {"http", "Web"}, 8008: {"http", "Web"},
	443: {"https", "Web (TLS)"}, 8443: {"https", "Web (TLS)"},
	5432: {"db", "PostgreSQL"}, 3306: {"db", "MySQL"}, 6379: {"db", "Redis"}, 27017: {"db", "MongoDB"}, 1433: {"db", "SQL Server"},
	5900: {"vnc", "VNC"}, 5901: {"vnc", "VNC"}, 3389: {"rdp", "RDP"},
	631: {"printer", "Yazıcı (CUPS)"}, 9100: {"printer", "Yazıcı (JetDirect)"},
	25: {"mail", "SMTP"}, 465: {"mail", "SMTP (TLS)"}, 587: {"mail", "SMTP (gönderim)"}, 143: {"mail", "IMAP"}, 993: {"mail", "IMAP (TLS)"},
	21: {"other", "FTP"}, 53: {"other", "DNS"},
}

// processKinds is matched against the process name (or the image name
// before ':' and after the last '/'), case-insensitively, by prefix.
var processKinds = []struct {
	prefix string
	kindInfo
}{
	{"sshd", kindInfo{"ssh", "SSH"}}, {"dropbear", kindInfo{"ssh", "SSH"}},
	{"nginx", kindInfo{"http", "Web (nginx)"}}, {"caddy", kindInfo{"http", "Web (Caddy)"}}, {"apache", kindInfo{"http", "Web (Apache)"}}, {"httpd", kindInfo{"http", "Web (Apache)"}},
	{"grafana", kindInfo{"http", "Grafana"}}, {"traefik", kindInfo{"http", "Traefik"}},
	{"postgres", kindInfo{"db", "PostgreSQL"}}, {"mysqld", kindInfo{"db", "MySQL"}}, {"mariadb", kindInfo{"db", "MariaDB"}}, {"redis", kindInfo{"db", "Redis"}}, {"mongod", kindInfo{"db", "MongoDB"}}, {"mongo", kindInfo{"db", "MongoDB"}},
	{"xvnc", kindInfo{"vnc", "VNC"}}, {"x11vnc", kindInfo{"vnc", "VNC"}}, {"vncserver", kindInfo{"vnc", "VNC"}}, {"xrdp", kindInfo{"rdp", "RDP"}},
	{"cupsd", kindInfo{"printer", "Yazıcı (CUPS)"}},
	{"postfix", kindInfo{"mail", "SMTP (Postfix)"}}, {"dovecot", kindInfo{"mail", "IMAP (Dovecot)"}},
}

func classify(s proto.Service) (kind, label string) {
	name := strings.ToLower(s.Process)
	if s.Container != "" {
		// image name: registry/path/name:tag → name
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		if i := strings.Index(name, ":"); i >= 0 {
			name = name[:i]
		}
	}
	port := 0
	if _, portStr, err := net.SplitHostPort(s.Addr); err == nil {
		port, _ = strconv.Atoi(portStr)
	}
	for _, p := range processKinds {
		if name != "" && strings.HasPrefix(name, p.prefix) {
			if p.kind == "http" && portKinds[port].kind == "https" {
				return "https", p.label // a web server on a TLS port
			}
			return p.kind, p.label
		}
	}
	if k, ok := portKinds[port]; ok {
		return k.kind, k.label
	}
	if s.Container != "" {
		return "container", s.Container
	}
	return "other", s.Process
}

// classifyServices fills Kind/Label where no active probe result is present.
func classifyServices(in []proto.Service) []proto.Service {
	out := make([]proto.Service, len(in))
	for i, s := range in {
		if !s.Probed {
			s.Kind, s.Label = classify(s)
		}
		out[i] = s
	}
	return out
}
