// Package agent implements the Transmitter endpoint: it keeps one
// multiplexed connection to the hub, reports listening ports, opens local
// listeners for forwarding rules and dials targets on the hub's request.
package agent

import (
	"context"
	"errors"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/buildinfo"
	"github.com/drs0me1/transmitter/internal/proto"
)

// Config is read from the environment by cmd/transmitter (or built by the
// hub for its embedded local agent).
type Config struct {
	HubURL             string // wss://host:port
	Name               string
	Token              string
	Fingerprint        string // "sha256:..." pins the hub certificate
	InsecureSkipVerify bool   // dev only
	DockerSock         string // path to docker.sock; "" = auto-detect /var/run/docker.sock, "off" = disabled
	StateDir           string // where hubs.json (pushed hub addresses) is kept; "" = memory only
	Logf               func(format string, args ...any)
}

func (c *Config) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

// Run connects to the hub and reconnects with backoff until ctx ends. Each
// round tries the candidate addresses in order (last good, configured,
// pushed fallbacks); the one that works is remembered in hubs.json.
func Run(ctx context.Context, cfg Config) error {
	if cfg.Name == "" || cfg.Token == "" || cfg.HubURL == "" {
		return errors.New("agent: HubURL, Name ve Token zorunlu")
	}
	keeper := &stateKeeper{dir: cfg.StateDir, st: loadHubState(cfg.StateDir), logf: cfg.logf}
	backoff := time.Second
	for {
		start := time.Now()
		connected := false
		for _, addr := range candidateAddrs(cfg, keeper.st) {
			sess, err := dial(ctx, cfg, addr)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				cfg.logf("bağlanamadı: %s: %v", addr.URL, err)
				continue
			}
			connected = true
			cfg.logf("hub'a bağlandı: %s", addr.URL)
			if keeper.st.Current != addr.URL || keeper.st.CurrentFP != addr.Fingerprint {
				keeper.st.Current, keeper.st.CurrentFP = addr.URL, addr.Fingerprint
				keeper.save()
			}
			s := &session{cfg: cfg, sess: sess, via: addr.URL, keeper: keeper}
			err = s.run(ctx)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			cfg.logf("bağlantı kapandı: %v", err)
			if time.Since(start) > time.Minute {
				backoff = time.Second
			}
			break // a new round starts with the last good address first
		}
		if !connected {
			cfg.logf("hiçbir hub adresine bağlanılamadı (%s sonra tekrar)", backoff)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// stateKeeper owns hubs.json for the life of Run; a directory that cannot be
// written is reported once and the state then lives in memory only.
type stateKeeper struct {
	dir    string
	st     hubState
	warned bool
	logf   func(string, ...any)
}

func (k *stateKeeper) save() {
	if k.dir == "" {
		return
	}
	if err := k.st.save(k.dir); err != nil && !k.warned {
		k.warned = true
		k.logf("hub adres listesi kaydedilemiyor (%s): %v — yalnızca bellekte tutulacak", k.dir, err)
	}
}

// session is one live hub connection.
type session struct {
	cfg  Config
	sess *yamux.Session
	ctrl *proto.Stream

	via    string       // address this session was dialed through
	keeper *stateKeeper // pushed hub address list

	mu        sync.Mutex
	rules     []proto.Rule
	fw        *forwarder
	probed    map[string]proto.Service // port → active probe result
	lastPorts map[string]bool          // ports in the last discovery report
	probeMu   sync.Mutex               // serializes probes
	scanMu    sync.Mutex               // serializes scans
}

func (s *session) run(ctx context.Context) error {
	defer s.sess.Close()
	st, err := s.sess.OpenStream()
	if err != nil {
		return err
	}
	s.ctrl = proto.NewStream(st)
	if err := s.ctrl.Send(proto.Msg{T: proto.THello, Agent: s.cfg.Name, OS: runtime.GOOS, Version: buildinfo.Version, Via: s.via}); err != nil {
		return err
	}
	s.fw = newForwarder(s)
	defer s.fw.closeAll()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-runCtx.Done()
		s.sess.Close()
	}()
	go s.acceptLoop()
	go s.pingLoop(runCtx)
	go s.fw.retryLoop(runCtx, retryInterval) // rules whose port was busy come up when it frees

	for {
		var m proto.Msg
		if err := s.ctrl.Recv(&m); err != nil {
			return err
		}
		switch m.T {
		case proto.TRules:
			s.mu.Lock()
			s.rules = m.Rules
			s.mu.Unlock()
			s.fw.reconcile(m.Rules)
		case proto.TScan:
			go s.scan(runCtx)
		case proto.TProbe:
			go s.handleProbe(runCtx, m.Target)
		case proto.THubAddrs:
			// Kept as fallbacks only; the current connection stays up.
			s.keeper.st.Addrs, s.keeper.st.ReceivedAt = m.HubAddrs, time.Now()
			s.keeper.save()
			s.cfg.logf("hub adres listesi alındı: %d adres", len(m.HubAddrs))
			s.ctrl.Send(proto.Msg{T: proto.THubAddrsOK})
		case proto.TPong, proto.TPing:
		}
	}
}

func (s *session) currentRules() []proto.Rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]proto.Rule(nil), s.rules...)
}

func (s *session) acceptLoop() {
	for {
		st, err := s.sess.AcceptStream()
		if err != nil {
			return
		}
		go s.handleAccept(st)
	}
}

func (s *session) pingLoop(ctx context.Context) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.ctrl.Send(proto.Msg{T: proto.TPing}); err != nil {
				return
			}
		}
	}
}

// scan answers one TScan: it lists listening ports (and Docker containers)
// once and reports them. The agent never scans on its own.
func (s *session) scan(ctx context.Context) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	items, err := ListListening(ctx)
	if err != nil {
		s.cfg.logf("port keşfi: %v", err)
	}
	if sock := dockerSocket(s.cfg.DockerSock); sock != "" {
		dockerItems, derr := ListDockerServices(ctx, sock)
		if derr != nil {
			s.cfg.logf("docker keşfi (%s): %v", sock, derr)
		}
		items = mergeServices(items, dockerItems)
	}
	if items == nil {
		items = []proto.Service{}
	}
	s.mu.Lock()
	if s.probed == nil {
		s.probed = map[string]proto.Service{}
	}
	items = applyProbed(items, s.probed)
	s.lastPorts = map[string]bool{}
	for _, it := range items {
		s.lastPorts[portOf(it.Addr)] = true
	}
	s.mu.Unlock()
	s.ctrl.Send(proto.Msg{T: proto.TServices, Items: items})
}
