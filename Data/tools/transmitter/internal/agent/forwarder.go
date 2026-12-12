package agent

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// forwarder owns the local listeners for rules whose ListenAgent is us. Rules
// whose port cannot be bound right now (busy, privileged) stay wanted and are
// retried by retryLoop until they open or the hub withdraws them.
type forwarder struct {
	s    *session // nil in unit tests; needed only to open dial streams
	name string
	logf func(string, ...any)
	send func(proto.Msg) error

	mu      sync.Mutex
	ls      map[string]*ruleListener // open listeners by rule ID
	want    map[string]proto.Rule    // enabled rules we must serve
	lastErr map[string]string        // last error reported to the hub per rule
}

type ruleListener struct {
	rule proto.Rule
	ln   net.Listener
}

// retryInterval is how often pending (unbindable) rules are retried.
const retryInterval = 15 * time.Second

func newForwarder(s *session) *forwarder {
	f := newForwarderWith(s.cfg.Name, s.cfg.logf, s.ctrl.Send)
	f.s = s
	return f
}

func newForwarderWith(name string, logf func(string, ...any), send func(proto.Msg) error) *forwarder {
	return &forwarder{name: name, logf: logf, send: send, ls: map[string]*ruleListener{}, want: map[string]proto.Rule{}, lastErr: map[string]string{}}
}

// reconcile makes the open listeners match the enabled rules we must serve and
// tries to open whatever is missing.
func (f *forwarder) reconcile(rules []proto.Rule) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.want = map[string]proto.Rule{}
	for _, r := range rules {
		if r.ListenAgent == f.name && r.Enabled {
			f.want[r.ID] = r
		}
	}
	for id, rl := range f.ls {
		if w, ok := f.want[id]; !ok || w.Listen != rl.rule.Listen {
			rl.ln.Close()
			delete(f.ls, id)
		} else {
			rl.rule = w // target may have changed; hub decides target anyway
		}
	}
	for id := range f.lastErr {
		if _, ok := f.want[id]; !ok {
			delete(f.lastErr, id)
		}
	}
	f.openPending()
}

// retry attempts the wanted rules that have no listener yet.
func (f *forwarder) retry() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openPending()
}

// retryLoop calls retry every interval until ctx ends.
func (f *forwarder) retryLoop(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			f.retry()
		}
	}
}

// listening reports whether the rule's local listener is open.
func (f *forwarder) listening(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.ls[id]
	return ok
}

// openPending opens listeners for wanted rules that lack one. The hub is told
// about a failure once per distinct message, and told "" when it clears.
// Caller holds f.mu.
func (f *forwarder) openPending() {
	for id, r := range f.want {
		if _, ok := f.ls[id]; ok {
			continue
		}
		ln, err := net.Listen("tcp", r.Listen)
		if err != nil {
			msg := listenErrorText(r.Listen, err)
			if f.lastErr[id] != msg {
				f.lastErr[id] = msg
				f.logf("kural %s: %s (%s sonra yeniden denenir)", r.ID, msg, retryInterval)
				f.send(proto.Msg{T: proto.TRuleError, Rule: r.ID, Msg: msg})
			}
			continue
		}
		if f.lastErr[id] != "" {
			f.logf("kural %s: yeniden denendi, şimdi dinleniyor", r.ID)
		}
		f.lastErr[id] = ""
		f.send(proto.Msg{T: proto.TRuleError, Rule: r.ID, Msg: ""})
		f.logf("kural %s: %s → %s@%s", r.ID, r.Listen, r.Target, r.TargetAgent)
		rl := &ruleListener{rule: r, ln: ln}
		f.ls[id] = rl
		go f.serve(rl)
	}
}

func (f *forwarder) closeAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, rl := range f.ls {
		rl.ln.Close()
		delete(f.ls, id)
	}
}

func (f *forwarder) serve(rl *ruleListener) {
	for {
		c, err := rl.ln.Accept()
		if err != nil {
			return
		}
		go f.handleConn(c, rl.rule.ID)
	}
}

// handleConn opens a "dial" stream to the hub for one accepted connection.
func (f *forwarder) handleConn(c net.Conn, ruleID string) {
	st, err := f.s.sess.OpenStream()
	if err != nil {
		c.Close()
		return
	}
	s := proto.NewStream(st)
	if err := s.Send(proto.Msg{T: proto.TDial, Rule: ruleID}); err != nil {
		s.Close()
		c.Close()
		return
	}
	st.SetReadDeadline(time.Now().Add(20 * time.Second))
	var reply proto.Msg
	if err := s.Recv(&reply); err != nil || reply.T != proto.TOK {
		if err == nil {
			f.logf("kural %s: bağlantı reddedildi: %s", ruleID, reply.Msg)
		}
		s.Close()
		c.Close()
		return
	}
	st.SetReadDeadline(time.Time{})
	proto.Pipe(c, s)
}

// listenErrorText explains a failed local listener; for a privileged port
// denied to the unprivileged agent it names the usual fix (a high port).
func listenErrorText(addr string, err error) string {
	port, _ := strconv.Atoi(proto.Port(addr))
	if port > 0 && port < 1024 && (errors.Is(err, syscall.EACCES) || strings.Contains(err.Error(), "permission denied")) {
		host := strings.TrimSuffix(addr, ":"+proto.Port(addr))
		return fmt.Sprintf("%s dinlenemiyor: 1024 altı port kök yetkisi ister, ajan kök değil; 1024 üstü bir port seçin (örn. %s:%d) — %v", addr, host, 10000+port, err)
	}
	return fmt.Sprintf("%s dinlenemiyor: %v", addr, err)
}
