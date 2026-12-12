package hub

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestSelectTLSMode(t *testing.T) {
	cases := []struct {
		cfg  Config
		want tlsMode
		err  bool
	}{
		{Config{}, tlsSelf, false},
		{Config{Domain: "tx.example.com"}, tlsACME, false},
		{Config{TrustedProxy: "127.0.0.1"}, tlsProxy, false},
		{Config{Domain: "tx.example.com", TrustedProxy: "127.0.0.1"}, "", true},
	}
	for _, c := range cases {
		got, err := selectTLSMode(c.cfg)
		if (err != nil) != c.err || got != c.want {
			t.Fatalf("%+v: got %q err=%v, want %q err=%v", c.cfg, got, err, c.want, c.err)
		}
	}
}

func TestSPKIPin(t *testing.T) {
	dir := t.TempDir()
	cf, kf := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := generateSelfSigned(cf, kf); err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(cf, kf)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pin := spkiPin(cert)
	if !strings.HasPrefix(pin, "sha256//") || len(pin) != len("sha256//")+44 {
		t.Fatalf("pin biçimi sha256//<44 base64>: %q", pin)
	}
}

func TestBindHint(t *testing.T) {
	eacces := errors.New("listen tcp :443: bind: " + syscall.EACCES.Error())
	wrapped := &errWithUnwrap{msg: eacces.Error(), inner: syscall.EACCES}
	if got := bindHint(wrapped, 443); !strings.Contains(got.Error(), "CAP_NET_BIND_SERVICE") {
		t.Fatalf("443 + EACCES ipucu içermeli: %v", got)
	}
	if got := bindHint(wrapped, 8443); strings.Contains(got.Error(), "CAP_NET_BIND_SERVICE") {
		t.Fatalf("8443 ipucu almamalı: %v", got)
	}
	other := errors.New("başka hata")
	if got := bindHint(other, 443); got != other {
		t.Fatalf("başka hata değişmemeli: %v", got)
	}
}

type errWithUnwrap struct {
	msg   string
	inner error
}

func (e *errWithUnwrap) Error() string { return e.msg }
func (e *errWithUnwrap) Unwrap() error { return e.inner }

func TestAgentFingerprintByMode(t *testing.T) {
	for _, c := range []struct {
		mode tlsMode
		url  string
		want string
	}{
		{tlsSelf, "wss://tx.example.com:443", "sha256:abc"}, {tlsACME, "wss://tx.example.com:443", ""}, {tlsProxy, "wss://tx.example.com:443", ""},
		{tlsACME, "wss://62.83.77.23:443", "sha256:abc"}, {tlsProxy, "wss://62.83.77.23:443", "sha256:abc"},
	} {
		h := &Hub{mode: c.mode, fp: "sha256:abc", cfg: Config{PublicURL: c.url}, reach: &reach{}}
		if got := h.agentFingerprint(); got != c.want {
			t.Fatalf("%s %s: got %q want %q", c.mode, c.url, got, c.want)
		}
	}
}

// Review finding: autocert refuses handshakes without SNI (the built-in
// agent dials 127.0.0.1) and for other names; those must get the
// self-signed certificate and must not pollute tls_error.
func TestACMEFallbackCertWithoutSNI(t *testing.T) {
	h := newTestHub(t, Config{Domain: "tx.example.com"})
	if err := h.loadSelfCert(); err != nil {
		t.Fatal(err)
	}
	tc := h.acmeTLSConfig()
	for _, sni := range []string{"", "other.example.net"} {
		c, err := tc.GetCertificate(&tls.ClientHelloInfo{ServerName: sni})
		if err != nil || c == nil || Fingerprint(c.Certificate[0]) != h.fp {
			t.Fatalf("SNI %q: kendinden imzalı sertifika bekleniyordu: %v %v", sni, c, err)
		}
	}
	if h.tlsError() != "" {
		t.Fatalf("yedek sertifika tls_error yazmamalı: %q", h.tlsError())
	}
}
