package hub

import (
	"sort"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

// AgentConn is one live agent session.
type AgentConn struct {
	Name  string
	Local bool

	sess *yamux.Session

	mu          sync.Mutex
	ctrl        *proto.Stream
	os, version string
	via         string // hub address the agent dialed (hello)
	addrsAcked  bool   // agent confirmed the last hub_addrs push
	services    []proto.Service
	scannedAt   time.Time                 // last services report; zero = never
	scanWait    chan struct{}             // closed by the next services report
	probeWait   map[string]chan proto.Msg // port → waiter for a probe result
	ruleErrors  map[string]string
	connectedAt time.Time
	lastSeen    time.Time
}

// AgentInfo is the read-only view served to the panel.
type AgentInfo struct {
	Name        string            `json:"name"`
	Label       string            `json:"label,omitempty"` // display name set in the panel
	Local       bool              `json:"local"`
	Online      bool              `json:"online"`
	OS          string            `json:"os,omitempty"`
	Version     string            `json:"version,omitempty"`
	ConnectedAt *time.Time        `json:"connected_at,omitempty"`
	LastSeen    *time.Time        `json:"last_seen,omitempty"`
	Services    []proto.Service   `json:"services"`
	RuleErrors  map[string]string `json:"rule_errors"`
	Via         string            `json:"via,omitempty"`
	AddrsAcked  bool              `json:"addrs_acked"`
	ScannedAt   *time.Time        `json:"scanned_at,omitempty"` // last scan report; absent = not scanned since connecting
}

func (a *AgentConn) info() AgentInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	errs := map[string]string{}
	for k, v := range a.ruleErrors {
		errs[k] = v
	}
	svcs := classifyServices(a.services)
	if svcs == nil {
		svcs = []proto.Service{}
	}
	c, l := a.connectedAt, a.lastSeen
	info := AgentInfo{Name: a.Name, Local: a.Local, Online: true, OS: a.os, Version: a.version,
		ConnectedAt: &c, LastSeen: &l, Services: svcs, RuleErrors: errs, Via: a.via, AddrsAcked: a.addrsAcked}
	if sa := a.scannedAt; !sa.IsZero() {
		info.ScannedAt = &sa
	}
	return info
}

func (a *AgentConn) touch() {
	a.mu.Lock()
	a.lastSeen = time.Now()
	a.mu.Unlock()
}

// sendCtrl writes a control message if the control stream is up.
func (a *AgentConn) sendCtrl(m proto.Msg) error {
	a.mu.Lock()
	c := a.ctrl
	a.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.Send(m)
}

// Registry tracks connected agents.
type Registry struct {
	mu             sync.RWMutex
	agents         map[string]*AgentConn
	remoteEver     bool
	lastRemoteSeen time.Time
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry { return &Registry{agents: map[string]*AgentConn{}} }

// Set registers ac, closing any previous session of the same name.
func (r *Registry) Set(ac *AgentConn) {
	r.mu.Lock()
	old := r.agents[ac.Name]
	r.agents[ac.Name] = ac
	if !ac.Local {
		r.remoteEver = true
		r.lastRemoteSeen = time.Now()
	}
	r.mu.Unlock()
	if old != nil && old != ac {
		old.sess.Close()
	}
}

// Remove unregisters ac if it is still the current session for its name.
func (r *Registry) Remove(ac *AgentConn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.agents[ac.Name] == ac {
		delete(r.agents, ac.Name)
		if !ac.Local {
			r.lastRemoteSeen = time.Now()
		}
	}
}

// Get returns the live session for name.
func (r *Registry) Get(name string) *AgentConn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.agents[name]
}

// Online returns live sessions keyed by name.
func (r *Registry) Online() map[string]*AgentConn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]*AgentConn, len(r.agents))
	for k, v := range r.agents {
		out[k] = v
	}
	return out
}

// RemoteStats reports whether any remote agent ever connected and when one
// was last seen (zero if never).
func (r *Registry) RemoteStats() (ever bool, lastSeen time.Time, onlineRemote int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.agents {
		if !a.Local {
			onlineRemote++
		}
	}
	return r.remoteEver, r.lastRemoteSeen, onlineRemote
}

// Broadcast sends m to every connected agent.
func (r *Registry) Broadcast(m proto.Msg) {
	for _, a := range r.Online() {
		a.sendCtrl(m)
	}
}

// CloseAll ends every session (shutdown).
func (r *Registry) CloseAll() {
	for _, a := range r.Online() {
		a.sess.Close()
	}
}

// Infos merges registered agents with live sessions into a sorted list.
func (r *Registry) Infos(registered []AgentRecord, localName string) []AgentInfo {
	live := r.Online()
	var out []AgentInfo
	seen := map[string]bool{}
	add := func(name string, local bool) {
		if seen[name] {
			return
		}
		seen[name] = true
		if a := live[name]; a != nil {
			out = append(out, a.info())
			return
		}
		out = append(out, AgentInfo{Name: name, Local: local, Services: []proto.Service{}, RuleErrors: map[string]string{}})
	}
	if localName != "" {
		add(localName, true)
	}
	for _, rec := range registered {
		add(rec.Name, false)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Local != out[j].Local {
			return out[i].Local
		}
		return out[i].Name < out[j].Name
	})
	if out == nil {
		out = []AgentInfo{}
	}
	return out
}

// AckedCount reports how many remote agents acknowledged the last hub_addrs
// push, and how many are online.
func (r *Registry) AckedCount() (acked, online int) {
	for _, a := range r.Online() {
		if a.Local {
			continue
		}
		online++
		a.mu.Lock()
		if a.addrsAcked {
			acked++
		}
		a.mu.Unlock()
	}
	return acked, online
}
