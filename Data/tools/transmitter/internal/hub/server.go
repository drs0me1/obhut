// Package hub implements the Transmitter hub: the HTTPS panel, the agent
// WebSocket endpoint, rule storage and the stream relay between agents.
package hub

import (
	"context"
	"crypto/tls"
	"crypto/x509"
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
	"sync/atomic"
	"time"

	"github.com/drs0me1/transmitter/internal/agent"
	"github.com/drs0me1/transmitter/internal/buildinfo"
)

// Config is read from the environment by cmd/transmitter.
type Config struct {
	Listen          string // ":8443"
	PanelListen     string // panel/management listener; "" = same listener as agents. e.g. "127.0.0.1:8444"
	DataDir         string
	AdminPassword   string // used only when no password is stored yet
	TLSCert, TLSKey string // optional; self-signed otherwise
	LocalAgent      string // name of the built-in agent, "" disables it
	PublicPort      int    // port agents use from outside (router maps it to Listen)
	PublicIPURL     string // "" disables public IP lookup
	BootstrapAgents string // "name:token,name2:token2" (dev/compose convenience)
	DockerSock      string // passed to the built-in agent; see agent.Config
	TrustedProxy    string // peer IP whose X-Forwarded-For is trusted ("" = none); e.g. "127.0.0.1" behind Caddy
	PublicURL       string // address agents dial, e.g. "wss://tx.example.com:443"; "" = derived from the public IP
	Domain          string // Let's Encrypt host name; sets mode "acme" (hub must listen on 443)
	ACMEEmail       string // optional contact for Let's Encrypt
	ACMEDirectory   string // optional ACME directory URL (staging for tests)
	DistDir         string // directory with agent binaries served under /dl
	Image           string // container image name shown in the Docker install command
}

// Hub is the running server.
type Hub struct {
	cfg          Config
	store        *Store
	reg          *Registry
	sessions     *Sessions
	limiter      *Limiter
	reach        *reach
	fp           string
	selfCert     tls.Certificate // hub's own certificate (self-signed or TLSCert/TLSKey)
	mode         tlsMode
	pin          string       // SPKI pin of the self-signed certificate (mode self only)
	tlsErr       atomic.Value // string: last ACME error
	localToken   string
	codes        *installCodes
	migration    *migration
	probeTimeout time.Duration // how long the probe API waits for the agent
	scanTimeout  time.Duration // how long the scan API waits for the agent's report
	port         int
	panelPort    int           // 0 when the panel shares the agent listener
	ready        chan struct{} // closed by Run once all listeners are bound
	startedAt    time.Time
}

// hubURL is the address agents should dial and where it comes from:
// "config" (PublicURL) or "ip" (derived from the public IP and PublicPort).
func (h *Hub) hubURL(publicIP string) (url, source string) {
	if u := strings.TrimRight(h.cfg.PublicURL, "/"); u != "" {
		return u, "config"
	}
	if publicIP == "" {
		publicIP = "<ev-kamu-ip>"
	}
	return "wss://" + publicIP + ":" + strconv.Itoa(h.cfg.PublicPort), "ip"
}

// httpsURL is the hub address for browsers and scripts (wss → https).
func (h *Hub) httpsURL() string {
	ip, _, _ := h.reach.snapshot()
	u, _ := h.hubURL(ip)
	if strings.HasPrefix(u, "wss://") {
		return "https://" + strings.TrimPrefix(u, "wss://")
	}
	return "http://" + strings.TrimPrefix(u, "ws://")
}

// distAvailable reports whether agent binaries can be served from DistDir.
func (h *Hub) distAvailable() bool {
	_, err := os.Stat(filepath.Join(h.cfg.DistDir, "SHA256SUMS"))
	return err == nil
}

// loadSelfCert loads (or creates) the hub's own certificate and records
// its fingerprint; every mode needs it, acme as the fallback certificate.
func (h *Hub) loadSelfCert() error {
	cert, fp, created, err := loadOrCreateCert(h.cfg.DataDir, h.cfg.TLSCert, h.cfg.TLSKey)
	if err != nil {
		return err
	}
	if created {
		log.Printf("kendinden imzalı TLS sertifikası üretildi")
	}
	h.selfCert, h.fp = cert, fp
	return nil
}

// behindProxy reports whether TLS is terminated by a trusted reverse proxy,
// in which case the hub's own certificate is never seen by agents.
func (h *Hub) behindProxy() bool { return h.mode == tlsProxy }

// agentFingerprint is the fingerprint agents must pin; "" when a CA-signed
// certificate (ACME or a reverse proxy) is what agents see.
func (h *Hub) agentFingerprint() string {
	if h.pinsOwnCert() {
		return h.fp
	}
	return ""
}

// pinsOwnCert reports whether agents see the hub's own certificate: in mode
// self, and at an IP address in every mode (no SNI: acme falls back to it and
// the proxy in front serves it, see vekil-sunucu-kurulumu Caddyfile).
func (h *Hub) pinsOwnCert() bool {
	if h.mode == tlsSelf {
		return true
	}
	ip, _, _ := h.reach.snapshot()
	hub, _ := h.hubURL(ip)
	u, err := url.Parse(hub)
	return err == nil && net.ParseIP(u.Hostname()) != nil
}

// New loads state and prepares the hub; Run starts serving.
func New(cfg Config) (*Hub, error) {
	if cfg.Listen == "" {
		cfg.Listen = ":8443"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	if cfg.PublicPort == 0 {
		cfg.PublicPort = 443
	}
	st, err := OpenStore(filepath.Join(cfg.DataDir, "state.json"))
	if err != nil {
		return nil, err
	}
	h := &Hub{cfg: cfg, store: st, reg: NewRegistry(), sessions: NewSessions(24 * time.Hour),
		limiter: NewLimiter(5, time.Minute), reach: &reach{url: cfg.PublicIPURL}, localToken: NewToken(),
		codes: newInstallCodes(15*time.Minute, time.Now), probeTimeout: 6 * time.Second, scanTimeout: 15 * time.Second, migration: newMigration(cfg.DataDir, time.Now),
		ready: make(chan struct{})}
	if err := h.ensureAdmin(); err != nil {
		return nil, err
	}
	if err := h.bootstrapAgents(); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *Hub) ensureAdmin() error {
	var have bool
	h.store.View(func(st *State) { have = st.Admin.PasswordHash != "" })
	if have {
		return nil
	}
	pw := h.cfg.AdminPassword
	generated := false
	if pw == "" {
		pw = NewToken()[:16]
		generated = true
	}
	hash, err := HashPassword(pw)
	if err != nil {
		return err
	}
	if err := h.store.Update(func(st *State) error { st.Admin.PasswordHash = hash; return nil }); err != nil {
		return err
	}
	if generated {
		log.Printf("İLK AÇILIŞ: yönetici şifresi üretildi (bir kez gösterilir): %s", pw)
	} else {
		log.Printf("ilk açılış: yönetici şifresi ortam değişkeninden ayarlandı")
	}
	return nil
}

// bootstrapAgents upserts agents given as "name:token,..." so a compose
// setup can start without a panel round-trip. Tokens are stored hashed.
func (h *Hub) bootstrapAgents() error {
	if strings.TrimSpace(h.cfg.BootstrapAgents) == "" {
		return nil
	}
	return h.store.Update(func(st *State) error {
		for _, pair := range strings.Split(h.cfg.BootstrapAgents, ",") {
			name, tok, ok := strings.Cut(strings.TrimSpace(pair), ":")
			if !ok || !ValidAgentName(name) || len(tok) < 16 {
				return fmt.Errorf("TRANSMITTER_BOOTSTRAP_AGENTS: geçersiz girdi %q (name:token, token ≥16 karakter)", pair)
			}
			if name == h.cfg.LocalAgent {
				return fmt.Errorf("ajan adı yerleşik ajanla çakışıyor: %q", name)
			}
			hash := HashToken(tok)
			found := false
			for i := range st.Agents {
				if st.Agents[i].Name == name {
					st.Agents[i].TokenHash = hash
					found = true
				}
			}
			if !found {
				st.Agents = append(st.Agents, AgentRecord{Name: name, TokenHash: hash, CreatedAt: time.Now()})
			}
		}
		return nil
	})
}

// Run serves until ctx is cancelled.
func (h *Hub) Run(ctx context.Context) error {
	mode, err := selectTLSMode(h.cfg)
	if err != nil {
		return err
	}
	h.mode = mode
	if err := h.loadSelfCert(); err != nil {
		return fmt.Errorf("TLS: %w", err)
	}
	// every mode: an IP address pins the own certificate (pinsOwnCert)
	if leaf, err := x509.ParseCertificate(h.selfCert.Certificate[0]); err == nil {
		h.pin = spkiPin(leaf)
	}
	var tlsCfg *tls.Config
	switch mode {
	case tlsACME:
		// Domain requests get Let's Encrypt; SNI-less (loopback) and foreign names fall back to the own certificate.
		tlsCfg = h.acmeTLSConfig()
		log.Printf("TLS modu: acme (Let's Encrypt, %s); yerel ajan parmak izi: %s", h.cfg.Domain, h.fp)
	case tlsSelf:
		log.Printf("TLS parmak izi (ajanlara TRANSMITTER_HUB_FINGERPRINT olarak verin): %s", h.fp)
		fallthrough
	default:
		log.Printf("TLS modu: %s", mode)
		tlsCfg = &tls.Config{Certificates: []tls.Certificate{h.selfCert}, MinVersion: tls.VersionTLS12}
	}

	listenPort := 0
	if _, p, err := net.SplitHostPort(h.cfg.Listen); err == nil {
		listenPort, _ = strconv.Atoi(p)
	}
	ln, err := net.Listen("tcp", h.cfg.Listen)
	if err != nil {
		return bindHint(err, listenPort)
	}
	h.port = ln.Addr().(*net.TCPAddr).Port
	h.startedAt = time.Now()

	errc := make(chan error, 2)
	var servers []*http.Server
	if h.cfg.PanelListen == "" {
		// One listener for everything. Plain HTTP on the TLS port (a bare "ip:443" in a browser) is redirected to https.
		srv := &http.Server{Handler: h.routes(), ReadHeaderTimeout: 10 * time.Second}
		servers = append(servers, srv)
		go func() { errc <- srv.Serve(tls.NewListener(redirectPlainHTTP(ln), tlsCfg)) }()
		log.Printf("hub dinliyor: https://127.0.0.1:%d  (dış adres: wss://<kamu-ip>:%d)  sürüm %s", h.port, h.cfg.PublicPort, buildinfo.Version)
	} else {
		// Split: the public port serves agents, install and migration only (plain HTTP → 404);
		// the panel and management API live on their own listener, normally loopback.
		pln, err := net.Listen("tcp", h.cfg.PanelListen)
		if err != nil {
			ln.Close()
			return fmt.Errorf("panel dinleyicisi %s: %w", h.cfg.PanelListen, err)
		}
		h.panelPort = pln.Addr().(*net.TCPAddr).Port
		agentSrv := &http.Server{Handler: h.agentRoutes(), ReadHeaderTimeout: 10 * time.Second}
		panelSrv := &http.Server{Handler: h.routes(), ReadHeaderTimeout: 10 * time.Second}
		servers = append(servers, agentSrv, panelSrv)
		go func() { errc <- agentSrv.Serve(tls.NewListener(rejectPlainHTTP(ln), tlsCfg)) }()
		go func() { errc <- panelSrv.Serve(tls.NewListener(redirectPlainHTTP(pln), tlsCfg)) }()
		log.Printf("hub dinliyor: ajan ucu https://127.0.0.1:%d (dış adres: wss://<kamu-ip>:%d), panel https://%s  sürüm %s", h.port, h.cfg.PublicPort, pln.Addr(), buildinfo.Version)
	}
	close(h.ready)

	go h.reach.run(ctx)
	go h.dnsWatch(ctx)
	if h.cfg.LocalAgent != "" {
		go func() {
			err := agent.Run(ctx, agent.Config{
				HubURL: "wss://127.0.0.1:" + strconv.Itoa(h.port), Name: h.cfg.LocalAgent, Token: h.localToken,
				Fingerprint: h.fp, DockerSock: h.cfg.DockerSock, Logf: func(f string, a ...any) { log.Printf("[yerel ajan] "+f, a...) },
			})
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("yerel ajan durdu: %v", err)
			}
		}()
	}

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

// Ports returns the bound agent port and panel port (0 when shared). Valid after Ready.
func (h *Hub) Ports() (agent, panel int) { return h.port, h.panelPort }
