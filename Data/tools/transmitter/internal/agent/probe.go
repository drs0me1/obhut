package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// probe identifies ONE listening port on this machine, on request only.
// Only loopback targets are accepted. It listens for a banner first and
// only then speaks: a TLS ClientHello, an HTTP GET, a Redis PING and a
// PostgreSQL SSLRequest — all harmless to a server that does not expect
// them. Total budget is about three seconds.
func probe(ctx context.Context, addr string) (kind, detail string, err error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "", "", err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return "", "", errors.New("tanıma yalnızca loopback adresler için yapılır")
	}
	ctx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()
	d := &net.Dialer{Timeout: 500 * time.Millisecond}
	dial := func() (net.Conn, error) { return d.DialContext(ctx, "tcp", addr) }

	// 1. Banner-first protocols (SSH, VNC, SMTP/FTP/IMAP/POP3, MySQL greeting).
	c, err := dial()
	if err != nil {
		return "", "", err
	}
	c.SetReadDeadline(time.Now().Add(600 * time.Millisecond))
	buf := make([]byte, 256)
	n, _ := c.Read(buf)
	c.Close()
	if n > 0 {
		if k, dt, ok := classifyBanner(buf[:n]); ok {
			return k, dt, nil
		}
	}

	// 2. TLS.
	if c, err = dial(); err == nil {
		c.SetDeadline(time.Now().Add(800 * time.Millisecond))
		tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true})
		if tc.Handshake() == nil {
			name := "TLS"
			if certs := tc.ConnectionState().PeerCertificates; len(certs) > 0 {
				if certs[0].Subject.CommonName != "" {
					name = certs[0].Subject.CommonName
				} else if len(certs[0].DNSNames) > 0 {
					name = certs[0].DNSNames[0]
				}
			}
			tc.Close()
			return "https", "TLS · " + name, nil
		}
		c.Close()
	}

	// 3. HTTP.
	client := &http.Client{Timeout: 800 * time.Millisecond, Transport: &http.Transport{DialContext: d.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if req, err := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/", nil); err == nil {
		if resp, err := client.Do(req); err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
			resp.Body.Close()
			return "http", httpDetail(resp, body), nil
		}
	}

	// 4. Redis.
	if c, err = dial(); err == nil {
		c.SetDeadline(time.Now().Add(400 * time.Millisecond))
		c.Write([]byte("PING\r\n"))
		n, _ = c.Read(buf)
		c.Close()
		if bytes.HasPrefix(buf[:n], []byte("+PONG")) {
			return "db", "Redis", nil
		}
		if bytes.HasPrefix(buf[:n], []byte("-NOAUTH")) {
			return "db", "Redis (şifreli)", nil
		}
	}

	// 5. PostgreSQL SSLRequest: the server answers a single 'S' or 'N'.
	if c, err = dial(); err == nil {
		c.SetDeadline(time.Now().Add(400 * time.Millisecond))
		c.Write([]byte{0, 0, 0, 8, 0x04, 0xd2, 0x16, 0x2f})
		n, _ = c.Read(buf[:1])
		c.Close()
		if n == 1 && (buf[0] == 'S' || buf[0] == 'N') {
			return "db", "PostgreSQL", nil
		}
	}
	return "other", "", nil
}

// classifyBanner recognises servers that talk first.
func classifyBanner(b []byte) (kind, detail string, ok bool) {
	// MySQL/MariaDB greeting: 3-byte length, seq, protocol version 10, NUL-terminated version.
	if len(b) > 5 && b[4] == 10 {
		if i := bytes.IndexByte(b[5:], 0); i > 0 {
			v := string(b[5 : 5+i])
			if strings.Contains(strings.ToLower(v), "mariadb") {
				return "db", "MariaDB " + v, true
			}
			return "db", "MySQL " + v, true
		}
	}
	line, _, _ := bufio.NewReader(bytes.NewReader(b)).ReadLine()
	s := strings.TrimSpace(string(line))
	if len(s) > 80 {
		s = s[:80]
	}
	switch {
	case strings.HasPrefix(s, "SSH-"):
		return "ssh", strings.TrimPrefix(s, "SSH-2.0-"), true
	case strings.HasPrefix(s, "RFB "):
		return "vnc", "VNC " + strings.TrimPrefix(s, "RFB "), true
	case strings.HasPrefix(s, "220"):
		u := strings.ToUpper(s)
		if strings.Contains(u, "FTP") {
			return "other", "FTP · " + strings.TrimSpace(s[3:]), true
		}
		return "mail", "SMTP · " + strings.TrimSpace(s[3:]), true
	case strings.HasPrefix(s, "* OK"):
		return "mail", "IMAP", true
	case strings.HasPrefix(s, "+OK"):
		return "mail", "POP3", true
	}
	if s != "" && isPrintable(s) {
		return "other", "banner: " + s, true
	}
	return "", "", false
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>\s*([^<]{1,80})`)

func httpDetail(resp *http.Response, body []byte) string {
	parts := []string{}
	if s := resp.Header.Get("Server"); s != "" {
		parts = append(parts, s)
	}
	if m := titleRe.FindSubmatch(body); m != nil {
		parts = append(parts, strings.TrimSpace(string(m[1])))
	}
	if len(parts) == 0 {
		return "HTTP " + resp.Status
	}
	return strings.Join(parts, " · ")
}

func isPrintable(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
