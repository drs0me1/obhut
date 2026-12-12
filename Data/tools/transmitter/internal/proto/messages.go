// Package proto defines the wire messages exchanged between hub and agents.
//
// Every yamux stream starts with one JSON line (a Header). A stream whose
// header is "hello" becomes the agent's control stream and carries further
// newline-delimited Msg values in both directions. A "dial" stream (agent →
// hub) or an "accept" stream (hub → agent) carries one reply line ("ok" or
// "err") and then raw TCP bytes.
package proto

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
)

// Version is the protocol version carried in every message.
const Version = 1

// Message kinds.
const (
	THello     = "hello"
	TRules     = "rules"
	TServices  = "services"
	TRuleError = "rule_error"
	TPing      = "ping"
	TPong      = "pong"
	TDial      = "dial"
	TAccept    = "accept"
	TOK        = "ok"
	TErr       = "err"
	// TProbe asks the agent to identify ONE listening port (Target); the
	// agent answers with TProbeResult (Target, Kind, Detail or Msg on error).
	TProbe       = "probe"
	TProbeResult = "probe_result"
	// TScan (hub → agent) asks for one scan of listening ports and Docker
	// containers; the agent answers with TServices. Agents never scan unasked.
	TScan = "scan"
	// THubAddrs (hub → agent) carries the ordered list of hub addresses the
	// agent should keep as fallbacks; the agent answers THubAddrsOK.
	THubAddrs   = "hub_addrs"
	THubAddrsOK = "hub_addrs_ok"
)

// HubAddr is one way to reach the hub. IP addresses must carry the hub's
// certificate fingerprint; host names are verified through the CA.
type HubAddr struct {
	URL         string `json:"url"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// Rule is a forwarding rule: connections accepted on ListenAgent:Listen are
// carried through the hub to TargetAgent, which dials Target.
type Rule struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	ListenAgent string `json:"listen_agent"`
	Listen      string `json:"listen"`
	TargetAgent string `json:"target_agent"`
	Target      string `json:"target"`
	Enabled     bool   `json:"enabled"`
}

// Service is a listening socket discovered on an agent host.
type Service struct {
	Proto     string `json:"proto"`
	Addr      string `json:"addr"`
	Process   string `json:"process,omitempty"`
	Container string `json:"container,omitempty"` // Docker container name, when discovered via the Docker API
	Kind      string `json:"kind,omitempty"`      // ssh, http, https, vnc, rdp, db, mail, printer, container, other
	Label     string `json:"label,omitempty"`     // short human label ("SSH", "PostgreSQL", "OpenSSH 9.2")
	Probed    bool   `json:"probed,omitempty"`    // Kind/Label come from an active probe, not the port table
}

// Msg is the single envelope used on control streams and as stream headers.
type Msg struct {
	V        int       `json:"v"`
	T        string    `json:"t"`
	Agent    string    `json:"agent,omitempty"`
	OS       string    `json:"os,omitempty"`
	Version  string    `json:"version,omitempty"`
	Rules    []Rule    `json:"rules,omitempty"`
	Items    []Service `json:"items,omitempty"`
	Rule     string    `json:"rule,omitempty"`
	Target   string    `json:"target,omitempty"`
	Msg      string    `json:"msg,omitempty"`
	Kind     string    `json:"kind,omitempty"`      // probe_result: service kind
	Detail   string    `json:"detail,omitempty"`    // probe_result: human-readable detail
	Via      string    `json:"via,omitempty"`       // hello: the hub address the agent connected to
	HubAddrs []HubAddr `json:"hub_addrs,omitempty"` // hub_addrs: ordered fallback list
}

// StreamWindow is the yamux receive window each side advertises per stream.
// yamux's 256 KiB default capped one stream at ~2.6 MB/s over a 64 ms link
// (measured 2026-12-05); it must stay below the 4 MiB WebSocket read limit.
const StreamWindow = 2 << 20

// WSReadLimit is the largest WebSocket message either end accepts. One yamux
// data frame is one message and can be as large as the stream window.
const WSReadLimit = 4 << 20

// MaxLine bounds a single JSON line to keep a misbehaving peer from
// exhausting memory.
const MaxLine = 1 << 20

// ErrLineTooLong is returned when a peer sends an oversized line.
var ErrLineTooLong = errors.New("proto: line too long")

// WriteMsg writes m as one JSON line.
func WriteMsg(w io.Writer, m Msg) error {
	if m.V == 0 {
		m.V = Version
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = w.Write(b)
	return err
}

// ReadMsg reads one JSON line from br.
func ReadMsg(br *bufio.Reader, m *Msg) error {
	line, err := br.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return ErrLineTooLong
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(line, m); err != nil {
		return fmt.Errorf("proto: bad message: %w", err)
	}
	if m.V != Version {
		return fmt.Errorf("proto: unsupported version %d", m.V)
	}
	return nil
}

// Stream wraps a raw stream with a buffered reader so that bytes read ahead
// while parsing the header are not lost when the stream is piped.
type Stream struct {
	R *bufio.Reader
	io.WriteCloser
	wmu sync.Mutex
}

// NewStream wraps rwc.
func NewStream(rwc io.ReadWriteCloser) *Stream {
	return &Stream{R: bufio.NewReaderSize(rwc, 32*1024), WriteCloser: rwc}
}

// Read reads buffered data first, then the underlying stream.
func (s *Stream) Read(p []byte) (int, error) { return s.R.Read(p) }

// Send writes one message, serialising concurrent writers.
func (s *Stream) Send(m Msg) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	return WriteMsg(s.WriteCloser, m)
}

// Recv reads one message.
func (s *Stream) Recv(m *Msg) error { return ReadMsg(s.R, m) }

// Pipe copies a<->b until either side closes, then closes both.
func Pipe(a, b io.ReadWriteCloser) {
	var once sync.Once
	done := func() {
		once.Do(func() {
			a.Close()
			b.Close()
		})
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); io.Copy(a, b); done() }()
	go func() { defer wg.Done(); io.Copy(b, a); done() }()
	wg.Wait()
}

// ValidateHostPort checks that addr is host:port with a numeric port and,
// when requireHost is set, a non-empty host.
func ValidateHostPort(addr string, requireHost bool) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("adres host:port biçiminde olmalı: %w", err)
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("geçersiz port %q", port)
	}
	if requireHost && host == "" {
		return errors.New("adres bir host içermeli")
	}
	return nil
}

// Port returns the port part of host:port ("" when unparsable).
func Port(addr string) string {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	return p
}
