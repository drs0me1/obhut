// Package hub implements the Transmitter hub as Obhut runs it (DD-299): the
// agent WebSocket endpoint and install scripts over TLS, the management API on
// a Unix socket for Konsol's backend, rule storage and the stream relay.
package hub

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/drs0me1/transmitter/internal/buildinfo"
	"github.com/drs0me1/transmitter/internal/proto"
)

// Config is read from the environment by cmd/transmitter.
type Config struct {
	Listen       string // agents' listener, e.g. "203.0.113.7:443"
	ManageSocket string // Unix socket of the management API (Obhut's Konsol backend); required
	DataDir      string
	PublicURL    string // address agents dial, e.g. "wss://203.0.113.7:443"; required
	// ServerTargets are the only addresses on this server a tunnel may reach, through the built-in target
	// ServerAgent (e.g. the Git server's loopback port). Empty: no tunnel reaches the server.
	ServerTargets []string
	DistDir       string // directory with agent binaries served under /dl
}

// Hub is the running server.
type Hub struct {
	cfg          Config
	store        *Store
	reg          *Registry
	limiter      *Limiter
	fp           string
	selfCert     tls.Certificate // the hub's own self-signed certificate, pinned by agents
	pin          string          // its SPKI pin (curl --pinnedpubkey)
	codes        *installCodes
	probeTimeout time.Duration // how long the probe API waits for the agent
	scanTimeout  time.Duration // how long the scan API waits for the agent's report
	port         int
	ready        chan struct{} // closed by Run once all listeners are bound
	startedAt    time.Time
}

// hubURL is the address agents dial.
func (h *Hub) hubURL() string { return strings.TrimRight(h.cfg.PublicURL, "/") }

// hubAddrs is the list a connecting agent keeps as its fallback (DD-305), every entry pinned by this hub's
// own fingerprint: the public name, when the address agents dial is one, then the listener's own IP
// address. The agent replaces its list on every connection, so the IP follows the server: an expired name
// still leaves the IP, and after a move the agents that come in by the name learn the new IP. The
// certificate is self-signed and names no host, so an entry without the pin would never connect.
func (h *Hub) hubAddrs() []proto.HubAddr {
	var out []proto.HubAddr
	if u, err := url.Parse(h.hubURL()); err == nil && u.Hostname() != "" && net.ParseIP(u.Hostname()) == nil {
		out = append(out, proto.HubAddr{URL: h.hubURL(), Fingerprint: h.fp})
	}
	if host, port, err := net.SplitHostPort(h.cfg.Listen); err == nil {
		if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
			out = append(out, proto.HubAddr{URL: "wss://" + net.JoinHostPort(host, port), Fingerprint: h.fp})
		}
	}
	return out
}

// httpsURL is the hub address for install scripts (wss → https).
func (h *Hub) httpsURL() string { return "https://" + strings.TrimPrefix(h.hubURL(), "wss://") }

// distAvailable reports whether agent binaries can be served from DistDir.
func (h *Hub) distAvailable() bool {
	_, err := os.Stat(filepath.Join(h.cfg.DistDir, "SHA256SUMS"))
	return err == nil
}

// loadSelfCert loads (or creates) the hub's own certificate and records its
// fingerprint and SPKI pin.
func (h *Hub) loadSelfCert() error {
	cert, fp, created, err := loadOrCreateCert(h.cfg.DataDir)
	if err != nil {
		return err
	}
	if created {
		log.Printf("kendinden imzalı TLS sertifikası üretildi")
	}
	h.selfCert, h.fp = cert, fp
	if leaf, err := x509.ParseCertificate(cert.Certificate[0]); err == nil {
		h.pin = spkiPin(leaf)
	}
	return nil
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

// New loads state and prepares the hub; Run starts serving.
func New(cfg Config) (*Hub, error) {
	if cfg.Listen == "" || cfg.ManageSocket == "" || cfg.PublicURL == "" {
		return nil, errors.New("hub: TRANSMITTER_LISTEN, TRANSMITTER_MANAGE_SOCKET ve TRANSMITTER_PUBLIC_URL zorunlu")
	}
	if !strings.HasPrefix(cfg.PublicURL, "wss://") {
		return nil, errors.New("hub: TRANSMITTER_PUBLIC_URL wss:// ile başlamalı")
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	st, err := OpenStore(filepath.Join(cfg.DataDir, "state.json"))
	if err != nil {
		return nil, err
	}
	h := &Hub{cfg: cfg, store: st, reg: NewRegistry(), limiter: NewLimiter(5, time.Minute),
		codes: newInstallCodes(15*time.Minute, time.Now), probeTimeout: 6 * time.Second, scanTimeout: 15 * time.Second,
		ready: make(chan struct{})}
	if err := h.loadSelfCert(); err != nil {
		return nil, fmt.Errorf("TLS: %w", err)
	}
	return h, nil
}

// Run serves until ctx is cancelled: agents over TLS on Listen, management
// over plain HTTP on the Unix socket (its file mode is the only gate).
func (h *Hub) Run(ctx context.Context) error {
	log.Printf("TLS parmak izi (ajanlar bununla doğrular): %s", h.fp)
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{h.selfCert}, MinVersion: tls.VersionTLS12}

	listenPort := 0
	if _, p, err := net.SplitHostPort(h.cfg.Listen); err == nil {
		listenPort, _ = strconv.Atoi(p)
	}
	ln, err := net.Listen("tcp", h.cfg.Listen)
	if err != nil {
		return bindHint(err, listenPort)
	}
	h.port = ln.Addr().(*net.TCPAddr).Port
	os.Remove(h.cfg.ManageSocket)
	// The socket's folder is the service's own 0700 runtime directory; the mode is a second lock.
	mln, err := net.Listen("unix", h.cfg.ManageSocket)
	if err == nil {
		err = os.Chmod(h.cfg.ManageSocket, 0o600)
	}
	if err != nil {
		ln.Close()
		return fmt.Errorf("yönetim soketi %s: %w", h.cfg.ManageSocket, err)
	}
	h.startedAt = time.Now()

	errc := make(chan error, 2)
	agentSrv := &http.Server{Handler: h.agentRoutes(), ReadHeaderTimeout: 10 * time.Second}
	manageSrv := &http.Server{Handler: h.manageRoutes(), ReadHeaderTimeout: 10 * time.Second}
	servers := []*http.Server{agentSrv, manageSrv}
	go func() { errc <- agentSrv.Serve(tls.NewListener(rejectPlainHTTP(ln), tlsCfg)) }()
	go func() { errc <- manageSrv.Serve(mln) }()
	log.Printf("hub dinliyor: ajanlar %s (%s), yönetim %s, sürüm %s", h.cfg.Listen, h.hubURL(), h.cfg.ManageSocket, buildinfo.Version)
	close(h.ready)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h.reg.CloseAll()
	var first error
	for _, srv := range servers {
		if err := srv.Shutdown(shutdownCtx); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Ready is closed once Run has bound its listeners (tests wait on it).
func (h *Hub) Ready() <-chan struct{} { return h.ready }

// Port returns the bound agent port. Valid after Ready.
func (h *Hub) Port() int { return h.port }
