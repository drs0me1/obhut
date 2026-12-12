package hub

import (
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/drs0me1/transmitter/internal/proto"
)

// Hub address list: the ordered ways agents can reach this hub (domain,
// IPs). Agents keep it as fallbacks. IP entries carry the hub's own
// certificate fingerprint, which is what a moved hub serves (the bundle
// carries tls/), so a bare address can still be verified.

const maxHubAddrs = 8

// normalizeHubAddrs validates a list for storage/push and fills the hub's
// fingerprint on IP entries that have none.
func (h *Hub) normalizeHubAddrs(in []proto.HubAddr) ([]proto.HubAddr, error) {
	if len(in) > maxHubAddrs {
		return nil, errors.New("en çok 8 adres")
	}
	out := []proto.HubAddr{}
	seen := map[string]bool{}
	for _, a := range in {
		u, err := completeHubURL(a.URL)
		if err != nil {
			return nil, err
		}
		a.URL = u.String()
		a.Fingerprint = strings.TrimSpace(a.Fingerprint)
		if net.ParseIP(u.Hostname()) != nil && a.Fingerprint == "" {
			a.Fingerprint = h.fp
		}
		if a.Fingerprint != "" && !strings.HasPrefix(a.Fingerprint, "sha256:") {
			return nil, errors.New("parmak izi sha256:<hex> biçiminde olmalı")
		}
		if seen[a.URL] {
			continue
		}
		seen[a.URL] = true
		out = append(out, a)
	}
	return out, nil
}

// currentHubAddrs is what a newly connected agent should receive: the
// migration list while a migration has produced one, else the stored list.
func (h *Hub) currentHubAddrs() []proto.HubAddr {
	if addrs := h.migration.addrs(); len(addrs) > 0 {
		return addrs
	}
	var addrs []proto.HubAddr
	h.store.View(func(st *State) { addrs = append([]proto.HubAddr(nil), st.HubAddrs...) })
	return addrs
}

// pushHubAddrs sends the list to every online remote agent and returns how
// many sends succeeded; acknowledgements arrive asynchronously.
func (h *Hub) pushHubAddrs(addrs []proto.HubAddr) (sent int) {
	for _, ac := range h.reg.Online() {
		if ac.Local {
			continue
		}
		ac.mu.Lock()
		ac.addrsAcked = false
		ac.mu.Unlock()
		if err := ac.sendCtrl(proto.Msg{T: proto.THubAddrs, HubAddrs: addrs}); err == nil {
			sent++
		}
	}
	log.Printf("hub adres listesi gönderildi: %d adres, %d ajan", len(addrs), sent)
	return sent
}

func (h *Hub) handleHubAddrsGet(w http.ResponseWriter, r *http.Request) {
	var addrs []proto.HubAddr
	h.store.View(func(st *State) { addrs = append([]proto.HubAddr{}, st.HubAddrs...) })
	writeJSON(w, http.StatusOK, map[string]any{"addrs": addrs})
}

func (h *Hub) handleHubAddrsPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Addrs []proto.HubAddr `json:"addrs"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek")
		return
	}
	addrs, err := h.normalizeHubAddrs(in.Addrs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.store.Update(func(st *State) error { st.HubAddrs = addrs; return nil }); err != nil {
		writeErr(w, http.StatusInternalServerError, "durum yazılamadı: "+err.Error())
		return
	}
	sent := h.pushHubAddrs(addrs)
	_, online := h.reg.AckedCount()
	writeJSON(w, http.StatusOK, map[string]any{"addrs": addrs, "sent": sent, "online": online})
}

// migrationAddrs is the list the old hub pushes once the new hub is ready:
// the domain (if any) first, then the target by IP with this hub's
// fingerprint (the bundle moved the same certificate).
func (h *Hub) migrationAddrs(rec *migrationRecord) []proto.HubAddr {
	var out []proto.HubAddr
	if d := h.domain(); d != "" {
		out = append(out, proto.HubAddr{URL: "wss://" + d + ":443"})
	}
	if rec.Mode == "proxy" {
		// The new hub listens on loopback behind a proxy that presents its own
		// certificate: an IP entry would never work, only the domain does.
		return out
	}
	target := rec.Target
	if strings.Contains(target, ":") && !strings.HasPrefix(target, "[") {
		target = "[" + target + "]" // IPv6 literal
	}
	out = append(out, proto.HubAddr{URL: "wss://" + target + ":" + strconv.Itoa(rec.Port), Fingerprint: h.fp})
	return out
}

// migrationStatus is the panel view with live agent counters.
func (h *Hub) migrationStatus() migrationStatus {
	st := h.migration.status(h.domain())
	st.AddrsAcked, st.AgentsOnline = h.reg.AckedCount()
	return st
}

// completeHubURL turns what people type ("1.2.3.4", "host:8443", "https://host",
// "wss://host") into wss://host:port; ws:// and anything else is refused.
func completeHubURL(raw string) (*url.URL, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" || strings.ContainsAny(raw, " \t") {
		return nil, errors.New("adres wss://sunucu:port biçiminde olmalı: " + raw)
	}
	if !strings.Contains(raw, "://") {
		raw = "wss://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" {
		return nil, errors.New("adres wss://sunucu:port biçiminde olmalı: " + raw)
	}
	switch u.Scheme {
	case "wss":
	case "https":
		u.Scheme = "wss"
	default:
		return nil, errors.New("yalnızca wss:// adresler kabul edilir: " + raw)
	}
	if u.Port() == "" {
		host := u.Hostname()
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		u.Host = host + ":443"
	}
	return u, nil
}
