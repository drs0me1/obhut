package hub

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// tlsMode says who presents the certificate agents and browsers see.
type tlsMode string

const (
	tlsSelf  tlsMode = "self"  // hub's own self-signed certificate; agents pin its fingerprint
	tlsACME  tlsMode = "acme"  // hub obtains a Let's Encrypt certificate for Config.Domain
	tlsProxy tlsMode = "proxy" // a trusted reverse proxy terminates TLS with its own certificate
)

// selectTLSMode derives the mode from the configuration; Domain and
// TrustedProxy are mutually exclusive because both claim TLS ownership.
func selectTLSMode(cfg Config) (tlsMode, error) {
	switch {
	case cfg.Domain != "" && cfg.TrustedProxy != "":
		return "", errors.New("TRANSMITTER_DOMAIN ve TRANSMITTER_TRUSTED_PROXY birlikte verilemez")
	case cfg.Domain != "":
		return tlsACME, nil
	case cfg.TrustedProxy != "":
		return tlsProxy, nil
	}
	return tlsSelf, nil
}

// spkiPin is curl's --pinnedpubkey form: "sha256//" + base64(SHA-256(SPKI)).
func spkiPin(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
}

// bindHint explains a privileged-port permission error.
func bindHint(err error, port int) error {
	if port < 1024 && errors.Is(err, syscall.EACCES) {
		return fmt.Errorf("%w (1024 altı port: root ya da AmbientCapabilities=CAP_NET_BIND_SERVICE gerekir)", err)
	}
	return err
}

// acmeTLSConfig builds the autocert-backed TLS config and records the last
// certificate error so the panel can show it.
func (h *Hub) acmeTLSConfig() *tls.Config {
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(filepath.Join(h.cfg.DataDir, "acme")),
		HostPolicy: autocert.HostWhitelist(h.cfg.Domain),
		Email:      h.cfg.ACMEEmail,
	}
	if h.cfg.ACMEDirectory != "" {
		m.Client = &acme.Client{DirectoryURL: h.cfg.ACMEDirectory}
	}
	tc := m.TLSConfig()
	get := tc.GetCertificate
	tc.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		// autocert needs SNI and only serves the domain; the built-in agent
		// dials 127.0.0.1 and scanners send anything, so those get the own
		// certificate and never count as an ACME failure.
		if hello.ServerName == "" || !strings.EqualFold(hello.ServerName, h.cfg.Domain) {
			return &h.selfCert, nil
		}
		c, err := get(hello)
		if err != nil {
			h.tlsErr.Store(err.Error())
		} else {
			h.tlsErr.Store("")
		}
		return c, err
	}
	tc.MinVersion = tls.VersionTLS12
	return tc
}

// tlsError is the last ACME failure ("" when none).
func (h *Hub) tlsError() string {
	if v, ok := h.tlsErr.Load().(string); ok {
		return v
	}
	return ""
}
