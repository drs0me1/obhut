package agent

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

// dial opens the WebSocket to the hub and wraps it in a yamux client.
// dial connects to one hub address; the fingerprint to pin comes with the
// address (the configured one for the primary, the pushed one for fallbacks).
func dial(ctx context.Context, cfg Config, addr proto.HubAddr) (*yamux.Session, error) {
	cfg.HubURL, cfg.Fingerprint = addr.URL, addr.Fingerprint
	tlsCfg, err := tlsConfig(cfg)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{TLSClientConfig: tlsCfg, Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 15 * time.Second}
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second}
	url := strings.TrimRight(cfg.HubURL, "/") + "/api/v1/agent/connect"
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+cfg.Token)
	hdr.Set("X-Agent-Name", cfg.Name)
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(dctx, url, &websocket.DialOptions{HTTPClient: client, HTTPHeader: hdr, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("%w (HTTP %d)", err, resp.StatusCode)
		}
		return nil, err
	}
	ws.SetReadLimit(proto.WSReadLimit)
	conn := websocket.NetConn(context.Background(), ws, websocket.MessageBinary)
	ycfg := yamux.DefaultConfig()
	ycfg.EnableKeepAlive = true
	ycfg.KeepAliveInterval = 20 * time.Second
	ycfg.ConnectionWriteTimeout = 30 * time.Second
	ycfg.MaxStreamWindowSize = proto.StreamWindow
	ycfg.LogOutput = nil
	ycfg.Logger = log.New(discard{}, "", 0)
	sess, err := yamux.Client(conn, ycfg)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return sess, nil
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// tlsConfig pins the hub certificate by SHA-256 fingerprint when one is
// configured; otherwise it falls back to normal CA verification (or none,
// for development).
func tlsConfig(cfg Config) (*tls.Config, error) {
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	switch {
	case cfg.Fingerprint != "":
		want := strings.ToLower(strings.TrimPrefix(cfg.Fingerprint, "sha256:"))
		if len(want) != 64 {
			return nil, errors.New("TRANSMITTER_HUB_FINGERPRINT sha256:<64 hex> biçiminde olmalı")
		}
		tc.InsecureSkipVerify = true
		tc.VerifyPeerCertificate = func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("sunucu sertifika göndermedi")
			}
			sum := sha256.Sum256(raw[0])
			if hex.EncodeToString(sum[:]) != want {
				return fmt.Errorf("hub sertifikası parmak iziyle eşleşmiyor (sha256:%s)", hex.EncodeToString(sum[:]))
			}
			return nil
		}
	case cfg.InsecureSkipVerify:
		tc.InsecureSkipVerify = true
	}
	return tc, nil
}
