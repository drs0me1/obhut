package hub

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/drs0me1/transmitter/internal/proto"
)

func newRuleID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return "r" + hex.EncodeToString(b)
}

// ServerAgent is the built-in target name for this server itself: the hub dials the rule's target, which
// must be one of Config.ServerTargets. No agent may take the name, and it never listens.
const ServerAgent = "obhut"

// normalizeRule validates r against the known agents and fills defaults.
// An empty listen host becomes 127.0.0.1 so a rule never binds all
// interfaces by accident.
func normalizeRule(st *State, serverTargets []string, r *proto.Rule) error {
	if r.ListenAgent == ServerAgent {
		return errors.New("sunucu dinleyen olamaz; yalnız hedeftir")
	}
	known := func(name string) bool {
		if name == ServerAgent {
			return true
		}
		for _, a := range st.Agents {
			if a.Name == name {
				return true
			}
		}
		return false
	}
	if !known(r.ListenAgent) {
		return fmt.Errorf("dinleyen ajan tanımlı değil: %q", r.ListenAgent)
	}
	if !known(r.TargetAgent) {
		return fmt.Errorf("hedef ajan tanımlı değil: %q", r.TargetAgent)
	}
	if err := proto.ValidateHostPort(r.Listen, false); err != nil {
		return fmt.Errorf("dinleme adresi: %w", err)
	}
	host, port, _ := net.SplitHostPort(r.Listen)
	if host == "" {
		host = "127.0.0.1"
	}
	r.Listen = net.JoinHostPort(host, port)
	if err := proto.ValidateHostPort(r.Target, true); err != nil {
		return fmt.Errorf("hedef adresi: %w", err)
	}
	if r.TargetAgent == ServerAgent && !slices.Contains(serverTargets, r.Target) {
		if len(serverTargets) == 0 {
			return errors.New("sunucuda tünelle ulaşılabilen bir servis yok")
		}
		return fmt.Errorf("sunucuda yalnız şu adreslere ulaşılır: %s", strings.Join(serverTargets, ", "))
	}
	if len(r.Name) > 64 {
		return errors.New("kural adı en fazla 64 karakter olabilir")
	}
	for _, x := range st.Rules {
		if x.ID == r.ID || x.ListenAgent != r.ListenAgent || !listenConflict(x.Listen, r.Listen) {
			continue
		}
		owner := x.Name
		if owner == "" {
			owner = x.ID
		}
		if x.Listen == r.Listen {
			return fmt.Errorf("%s üzerinde %s zaten başka bir kural tarafından kullanılıyor (%s)", r.ListenAgent, r.Listen, owner)
		}
		return fmt.Errorf("%s üzerinde %s, %q kuralının %s adresiyle aynı portu kullanır (0.0.0.0 ve :: tüm adresleri, localhost 127.0.0.1'i kapsar)", r.ListenAgent, r.Listen, owner, x.Listen)
	}
	return nil
}

// listenConflict reports whether two listen addresses on the same agent would
// fight over one port: same port and the same host once localhost is read as
// 127.0.0.1, or either host is a wildcard (0.0.0.0, ::) that takes every address.
func listenConflict(a, b string) bool {
	ah, ap, err1 := net.SplitHostPort(a)
	bh, bp, err2 := net.SplitHostPort(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	if ap != bp {
		return false
	}
	ah, bh = canonicalListenHost(ah), canonicalListenHost(bh)
	return ah == bh || isWildcardHost(ah) || isWildcardHost(bh)
}

func canonicalListenHost(h string) string {
	h = strings.ToLower(h)
	if h == "localhost" {
		return "127.0.0.1"
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.String()
	}
	return h
}

func isWildcardHost(h string) bool {
	ip := net.ParseIP(h)
	return h == "" || (ip != nil && ip.IsUnspecified())
}
