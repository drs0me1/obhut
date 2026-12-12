package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/buildinfo"
	"github.com/drs0me1/transmitter/internal/proto"
	"github.com/drs0me1/transmitter/internal/web"
)

const sessionCookie = "tx_session"

var errAgentNotFound = errors.New("ajan bulunamadı")

// routes is the full handler: panel, login, management API and the agent-facing
// endpoints. It serves the single listener, or the panel listener when
// PanelListen splits them.
func (h *Hub) routes() http.Handler { return h.buildRoutes(true) }

// agentRoutes is what the public port serves when the panel has its own
// listener: only what agents and install/migration scripts need. Everything
// else is 404, so the panel is not discoverable from the internet.
func (h *Hub) agentRoutes() http.Handler { return h.buildRoutes(false) }

func (h *Hub) buildRoutes(panel bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/agent/connect", h.handleAgentConnect)
	mux.HandleFunc("GET /install/{code}", h.handleInstallScript)
	mux.HandleFunc("GET /install/{code}/env", h.handleInstallEnv)
	mux.HandleFunc("GET /dl/{file}", h.handleDL)
	mux.HandleFunc("GET /migrate/{token}", h.handleMigrateScript)
	mux.HandleFunc("GET /migrate/{token}/bundle", h.handleMigrateBundle)
	mux.HandleFunc("POST /migrate/{token}/report", h.handleMigrateReport)
	mux.HandleFunc("GET /api/v1/health", h.handleHealth)
	if panel {
		h.panelRoutes(mux)
	}

	// CSRF guard: every state-changing API call must carry the custom header,
	// which a cross-site form cannot set.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Header.Get("X-Requested-With") != "transmitter" {
			writeErr(w, http.StatusForbidden, "X-Requested-With başlığı eksik")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// panelRoutes adds login, the session-protected management API and the static
// panel to mux.
func (h *Hub) panelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/login", h.handleLogin)
	mux.HandleFunc("POST /api/v1/logout", h.handleLogout)
	mux.HandleFunc("GET /api/v1/me", h.handleMe)

	auth := func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c, _ := r.Cookie(sessionCookie)
			if c == nil || !h.sessions.Valid(c.Value) {
				writeErr(w, http.StatusUnauthorized, "giriş gerekli")
				return
			}
			fn(w, r)
		}
	}
	mux.HandleFunc("GET /api/v1/status", auth(h.handleStatus))
	mux.HandleFunc("GET /api/v1/agents", auth(h.handleAgents))
	mux.HandleFunc("POST /api/v1/agents", auth(h.writable(h.handleCreateAgent)))
	mux.HandleFunc("DELETE /api/v1/agents/{name}", auth(h.writable(h.handleDeleteAgent)))
	mux.HandleFunc("POST /api/v1/agents/{name}/install", auth(h.writable(h.handleReinstallAgent)))
	mux.HandleFunc("PUT /api/v1/agents/{name}/label", auth(h.writable(h.handleAgentLabel)))
	mux.HandleFunc("POST /api/v1/agents/{name}/probe", auth(h.handleProbeAgent))
	mux.HandleFunc("POST /api/v1/agents/{name}/scan", auth(h.handleScanAgent))
	mux.HandleFunc("GET /api/v1/rules", auth(h.handleRules))
	mux.HandleFunc("POST /api/v1/rules", auth(h.writable(h.handleCreateRule)))
	mux.HandleFunc("PUT /api/v1/rules/{id}", auth(h.writable(h.handleUpdateRule)))
	mux.HandleFunc("DELETE /api/v1/rules/{id}", auth(h.writable(h.handleDeleteRule)))
	mux.HandleFunc("POST /api/v1/settings/password", auth(h.writable(h.handlePassword)))
	mux.HandleFunc("GET /api/v1/hub-addrs", auth(h.handleHubAddrsGet))
	mux.HandleFunc("PUT /api/v1/hub-addrs", auth(h.writable(h.handleHubAddrsPut)))
	mux.HandleFunc("POST /api/v1/migrate/check", auth(h.handleMigrateCheck))
	mux.HandleFunc("POST /api/v1/migrate/start", auth(h.handleMigrateStart))
	mux.HandleFunc("GET /api/v1/migrate/status", auth(h.handleMigrateStatus))
	mux.HandleFunc("POST /api/v1/migrate/cancel", auth(h.handleMigrateCancel))
	mux.Handle("GET /", web.Handler())
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// clientIP is the peer address; when the peer is the configured trusted
// reverse proxy (TRANSMITTER_TRUSTED_PROXY), the last X-Forwarded-For entry,
// which that proxy appended, is used instead.
func (h *Hub) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if h.cfg.TrustedProxy != "" && host == h.cfg.TrustedProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return host
}

// --- auth ---------------------------------------------------------------

func (h *Hub) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow(h.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "çok fazla deneme; bir dakika bekleyin")
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek")
		return
	}
	var hash string
	h.store.View(func(st *State) { hash = st.Admin.PasswordHash })
	if !CheckPassword(hash, in.Password) {
		writeErr(w, http.StatusUnauthorized, "şifre yanlış")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: h.sessions.New(), Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int((24 * time.Hour).Seconds())})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Hub) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, _ := r.Cookie(sessionCookie); c != nil {
		h.sessions.Delete(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Hub) handleMe(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie(sessionCookie)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": c != nil && h.sessions.Valid(c.Value)})
}

func (h *Hub) handlePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := readJSON(r, &in); err != nil || len(in.New) < 8 {
		writeErr(w, http.StatusBadRequest, "yeni şifre en az 8 karakter olmalı")
		return
	}
	err := h.store.Update(func(st *State) error {
		if !CheckPassword(st.Admin.PasswordHash, in.Current) {
			return errors.New("mevcut şifre yanlış")
		}
		hash, err := HashPassword(in.New)
		if err != nil {
			return err
		}
		st.Admin.PasswordHash = hash
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- status / agents ----------------------------------------------------

func (h *Hub) handleStatus(w http.ResponseWriter, r *http.Request) {
	var registered int
	h.store.View(func(st *State) { registered = len(st.Agents) })
	ever, lastSeen, onlineRemote := h.reg.RemoteStats()
	ip, ipErr, at := h.reach.snapshot()
	lan := lanIP()
	hubURL, src := h.hubURL(ip)
	lvl, txt := warning(registered, ever, lastSeen, onlineRemote, hubURL, src == "config", lan, h.port)
	writeJSON(w, http.StatusOK, map[string]any{
		"version": buildinfo.Version, "listen_port": h.port, "public_port": h.cfg.PublicPort,
		"hub_url": hubURL, "hub_url_source": src, "behind_proxy": h.behindProxy(), "panel_listen": h.cfg.PanelListen,
		"public_ip": ip, "public_ip_error": ipErr, "public_ip_checked_at": at, "lan_ip": lan,
		"fingerprint": h.fp, "local_agent": h.cfg.LocalAgent, "started_at": h.startedAt,
		"tls_mode": string(h.mode), "tls_error": h.tlsError(), "spki_pin": h.pin,
		"dist_available": h.distAvailable(), "image": h.cfg.Image,
		"agents_registered": registered, "agents_online_remote": onlineRemote,
		"remote_ever_connected": ever, "warning_level": lvl, "warning": txt,
		"readonly": h.migration.readOnly(), "domain": h.domain(),
	})
}

func (h *Hub) handleAgents(w http.ResponseWriter, r *http.Request) {
	var recs []AgentRecord
	labels := map[string]string{}
	h.store.View(func(st *State) {
		recs = st.Agents
		for k, v := range st.Labels {
			labels[k] = v
		}
	})
	infos := h.reg.Infos(recs, h.cfg.LocalAgent)
	for i := range infos {
		infos[i].Label = labels[infos[i].Name]
	}
	writeJSON(w, http.StatusOK, infos)
}

const maxLabelRunes = 40

// foldLabel is the comparison key for duplicate labels: case-insensitive, and
// the Turkish İ/I/ı/i all count as one letter so "İş" and "IŞ" collide.
func foldLabel(s string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		switch r {
		case 'İ', 'I', 'ı':
			return 'i'
		}
		return r
	}, s))
}

// handleAgentLabel sets or clears an agent's display name. Only the panel uses
// it; the agent's internal name and token are untouched.
func (h *Hub) handleAgentLabel(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var in struct {
		Label string `json:"label"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek")
		return
	}
	label := strings.TrimSpace(in.Label)
	if utf8.RuneCountInString(label) > maxLabelRunes {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("görünen ad en fazla %d karakter olabilir", maxLabelRunes))
		return
	}
	for _, c := range label {
		if unicode.IsControl(c) {
			writeErr(w, http.StatusBadRequest, "görünen ad kontrol karakteri içeremez")
			return
		}
	}
	err := h.store.Update(func(st *State) error {
		known := name != "" && name == h.cfg.LocalAgent
		for _, a := range st.Agents {
			if a.Name == name {
				known = true
			}
		}
		if !known {
			return errAgentNotFound
		}
		if label == "" {
			delete(st.Labels, name)
			return nil
		}
		for other, l := range st.Labels {
			if other != name && foldLabel(l) == foldLabel(label) {
				return fmt.Errorf("%q adı zaten %s ajanında kullanılıyor", label, other)
			}
		}
		if st.Labels == nil {
			st.Labels = map[string]string{}
		}
		st.Labels[name] = label
		return nil
	})
	switch {
	case errors.Is(err, errAgentNotFound):
		writeErr(w, http.StatusNotFound, "ajan bulunamadı")
	case err != nil:
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Hub) handleCreateAgent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &in); err != nil || !ValidAgentName(in.Name) {
		writeErr(w, http.StatusBadRequest, "ajan adı: küçük harf, rakam ve tire, en fazla 32 karakter")
		return
	}
	if in.Name == h.cfg.LocalAgent {
		writeErr(w, http.StatusBadRequest, "bu ad yerleşik ajana ait")
		return
	}
	tok := NewToken()
	err := h.store.Update(func(st *State) error {
		for _, a := range st.Agents {
			if a.Name == in.Name {
				return errors.New("bu adda bir ajan zaten var")
			}
		}
		st.Agents = append(st.Agents, AgentRecord{Name: in.Name, TokenHash: HashToken(tok), CreatedAt: time.Now()})
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, h.agentIssued(in.Name, tok))
}

// installCommands is what the panel shows after an agent is created: copy-paste
// commands that fetch the install script with the one-time code.
type installCommands struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
	Linux     string    `json:"linux"`
	Windows   string    `json:"windows,omitempty"`
	Docker    string    `json:"docker"`
}

// curlFlags pins the hub's own certificate when agents cannot rely on a CA.
func (h *Hub) curlFlags() string {
	if h.pinsOwnCert() {
		return "-fsSLk --pinnedpubkey '" + h.pin + "'"
	}
	return "-fsSL"
}

// windowsCommand is pasted into an administrator PowerShell. With a CA
// certificate it is the usual irm | iex; with the own certificate the pin must
// be set before anything can be fetched, so a one-line bootstrap compiles
// txPinSource and fetches the script through the pinned client.
func (h *Hub) windowsCommand(base string) string {
	url := base + ".ps1"
	if !h.pinsOwnCert() {
		return "irm " + url + " | iex"
	}
	return "$p='" + h.pinHex() + "'; if (-not ('TxPin' -as [type])) { Add-Type -ReferencedAssemblies System.Net.Http -TypeDefinition '" + txPinSource + "' }; " +
		"iex ([TxPin]::Client($p).GetStringAsync('" + url + "').GetAwaiter().GetResult())"
}

func (h *Hub) installCommands(e installEntry) installCommands {
	base := h.httpsURL() + "/install/" + e.Code
	curl := "curl " + h.curlFlags() + " "
	return installCommands{
		Code: e.Code, ExpiresAt: e.Expires,
		Linux:   curl + base + " | sh",
		Windows: h.windowsCommand(base),
		Docker: curl + base + "/env -o transmitter-agent.env\n" +
			"docker run -d --name transmitter-agent --restart unless-stopped --network host --pid host " +
			"-v /var/run/docker.sock:/var/run/docker.sock:ro --env-file transmitter-agent.env " + h.cfg.Image + " agent",
	}
}

// agentIssued is the response for a freshly created or reinstalled agent:
// the token is returned exactly once; only its hash is stored. The address
// and fingerprint are what the agent's env file needs (fingerprint empty
// when a CA-signed certificate is what agents see).
func (h *Hub) agentIssued(name, tok string) map[string]any {
	ip, _, _ := h.reach.snapshot()
	hubURL, _ := h.hubURL(ip)
	e := h.codes.Issue(name, tok)
	return map[string]any{"name": name, "token": tok, "hub_url": hubURL, "fingerprint": h.agentFingerprint(), "install": h.installCommands(e)}
}

// handleReinstallAgent mints a new token (the hub keeps only hashes, so a new
// install script needs one). The old token stays valid for tokenGrace or until
// the new one first connects; the live session is left alone, and the new
// agent connecting under the same name replaces it (Registry.Set).
func (h *Hub) handleReinstallAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == h.cfg.LocalAgent {
		writeErr(w, http.StatusBadRequest, "yerleşik ajan kurulmaz")
		return
	}
	tok := NewToken()
	found := false
	err := h.store.Update(func(st *State) error {
		for i := range st.Agents {
			if st.Agents[i].Name == name {
				st.Agents[i].PrevTokenHash, st.Agents[i].PrevTokenUntil = st.Agents[i].TokenHash, time.Now().Add(tokenGrace)
				st.Agents[i].TokenHash = HashToken(tok)
				found = true
			}
		}
		if !found {
			return errAgentNotFound
		}
		return nil
	})
	if errors.Is(err, errAgentNotFound) {
		writeErr(w, http.StatusNotFound, "ajan bulunamadı")
		return
	}
	if err != nil {
		// The new token is not persisted; handing it out would strand the agent.
		writeErr(w, http.StatusInternalServerError, "durum yazılamadı: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, h.agentIssued(name, tok))
}

func (h *Hub) handleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	err := h.store.Update(func(st *State) error {
		for _, rule := range st.Rules {
			if rule.ListenAgent == name || rule.TargetAgent == name {
				return errors.New("önce bu ajanı kullanan kuralları silin")
			}
		}
		kept := st.Agents[:0]
		found := false
		for _, a := range st.Agents {
			if a.Name == name {
				found = true
				continue
			}
			kept = append(kept, a)
		}
		if !found {
			return errors.New("ajan bulunamadı")
		}
		st.Agents = kept
		delete(st.Labels, name)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if ac := h.reg.Get(name); ac != nil && !ac.Local {
		ac.sess.Close()
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleProbeAgent asks ONE agent to identify ONE of its listening ports.
// There is deliberately no bulk form: a probe is a user-initiated action
// on a single row.
func (h *Hub) handleProbeAgent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Addr string `json:"addr"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek")
		return
	}
	ac := h.reg.Get(r.PathValue("name"))
	if ac == nil {
		writeErr(w, http.StatusConflict, "ajan çevrimdışı")
		return
	}
	port := proto.Port(in.Addr)
	ac.mu.Lock()
	known := false
	for _, s := range ac.services {
		known = known || proto.Port(s.Addr) == port
	}
	ch := make(chan proto.Msg, 1)
	if known {
		if ac.probeWait == nil {
			ac.probeWait = map[string]chan proto.Msg{}
		}
		ac.probeWait[port] = ch
	}
	ac.mu.Unlock()
	if port == "" || !known {
		writeErr(w, http.StatusBadRequest, "port ajanın dinleme listesinde yok")
		return
	}
	if err := ac.sendCtrl(proto.Msg{T: proto.TProbe, Target: "127.0.0.1:" + port}); err != nil {
		writeErr(w, http.StatusBadGateway, "ajana iletilemedi: "+err.Error())
		return
	}
	target := "127.0.0.1:" + port
	select {
	case m := <-ch:
		if m.Msg != "" {
			log.Printf("tanıma: %s %s → hata: %s", ac.Name, target, m.Msg)
			writeErr(w, http.StatusBadGateway, m.Msg)
			return
		}
		log.Printf("tanıma: %s %s → %s (%s)", ac.Name, target, m.Kind, m.Detail)
		writeJSON(w, http.StatusOK, map[string]string{"addr": in.Addr, "kind": m.Kind, "detail": m.Detail})
	case <-time.After(h.probeTimeout):
		ac.mu.Lock()
		delete(ac.probeWait, port)
		ac.mu.Unlock()
		log.Printf("tanıma: %s %s → zaman aşımı", ac.Name, target)
		writeErr(w, http.StatusGatewayTimeout, "ajan zamanında yanıt vermedi")
	}
}

// handleScanAgent asks one agent to scan its listening ports and Docker
// containers once and waits for the report. Agents do not scan on their own.
func (h *Hub) handleScanAgent(w http.ResponseWriter, r *http.Request) {
	ac := h.reg.Get(r.PathValue("name"))
	if ac == nil {
		writeErr(w, http.StatusConflict, "ajan çevrimdışı")
		return
	}
	ac.mu.Lock()
	if ac.scanWait == nil {
		ac.scanWait = make(chan struct{})
	}
	ch := ac.scanWait
	ac.mu.Unlock()
	if err := ac.sendCtrl(proto.Msg{T: proto.TScan}); err != nil {
		writeErr(w, http.StatusBadGateway, "ajana iletilemedi: "+err.Error())
		return
	}
	select {
	case <-ch:
		writeJSON(w, http.StatusOK, ac.info())
	case <-time.After(h.scanTimeout):
		writeErr(w, http.StatusGatewayTimeout, "ajan zamanında yanıt vermedi (eski sürüm ajan bu isteği tanımaz; kendi aralığıyla bildirir)")
	}
}

// --- rules --------------------------------------------------------------

type ruleView struct {
	proto.Rule
	ListenOnline bool   `json:"listen_online"`
	TargetOnline bool   `json:"target_online"`
	Error        string `json:"error,omitempty"`
}

func (h *Hub) ruleViews() []ruleView {
	live := h.reg.Online()
	out := []ruleView{}
	for _, r := range h.store.Rules() {
		v := ruleView{Rule: r}
		if a := live[r.ListenAgent]; a != nil {
			v.ListenOnline = true
			a.mu.Lock()
			v.Error = a.ruleErrors[r.ID]
			a.mu.Unlock()
		}
		v.TargetOnline = live[r.TargetAgent] != nil
		out = append(out, v)
	}
	return out
}

func (h *Hub) handleRules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.ruleViews())
}

func (h *Hub) pushRules() {
	h.reg.Broadcast(proto.Msg{T: proto.TRules, Rules: h.store.Rules()})
}

func (h *Hub) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var in proto.Rule
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek: "+err.Error())
		return
	}
	in.ID = newRuleID()
	err := h.store.Update(func(st *State) error {
		if err := normalizeRule(st, h.cfg.LocalAgent, &in); err != nil {
			return err
		}
		st.Rules = append(st.Rules, in)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	h.pushRules()
	writeJSON(w, http.StatusCreated, in)
}

func (h *Hub) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in proto.Rule
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek: "+err.Error())
		return
	}
	in.ID = id
	err := h.store.Update(func(st *State) error {
		for i := range st.Rules {
			if st.Rules[i].ID == id {
				if err := normalizeRule(st, h.cfg.LocalAgent, &in); err != nil {
					return err
				}
				st.Rules[i] = in
				return nil
			}
		}
		return errors.New("kural bulunamadı")
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	h.pushRules()
	writeJSON(w, http.StatusOK, in)
}

func (h *Hub) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := h.store.Update(func(st *State) error {
		for i := range st.Rules {
			if st.Rules[i].ID == id {
				st.Rules = append(st.Rules[:i], st.Rules[i+1:]...)
				return nil
			}
		}
		return errors.New("kural bulunamadı")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	h.pushRules()
	w.WriteHeader(http.StatusNoContent)
}

// --- agent transport ----------------------------------------------------

func (h *Hub) authenticateAgent(r *http.Request) (name string, local bool, ok bool) {
	name = r.Header.Get("X-Agent-Name")
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if name == "" || tok == "" || !ValidAgentName(name) {
		return "", false, false
	}
	if h.cfg.LocalAgent != "" && name == h.cfg.LocalAgent {
		return name, true, TokenMatches(tok, HashToken(h.localToken)) && h.clientIP(r) == "127.0.0.1"
	}
	retirePrev := false
	h.store.View(func(st *State) {
		for _, a := range st.Agents {
			if a.Name != name {
				continue
			}
			switch {
			case TokenMatches(tok, a.TokenHash):
				ok = true
				retirePrev = a.PrevTokenHash != ""
			case a.PrevTokenHash != "" && time.Now().Before(a.PrevTokenUntil) && TokenMatches(tok, a.PrevTokenHash):
				ok = true // grace after a reinstall: the old agent may still reconnect
			}
		}
	})
	if retirePrev {
		// The new token is in use: the previous one is retired at once.
		h.store.Update(func(st *State) error {
			for i := range st.Agents {
				if st.Agents[i].Name == name {
					st.Agents[i].PrevTokenHash, st.Agents[i].PrevTokenUntil = "", time.Time{}
				}
			}
			return nil
		})
	}
	return name, false, ok
}

func (h *Hub) handleAgentConnect(w http.ResponseWriter, r *http.Request) {
	name, local, ok := h.authenticateAgent(r)
	if !ok {
		if !h.limiter.Allow("agent:" + h.clientIP(r)) {
			writeErr(w, http.StatusTooManyRequests, "çok fazla deneme")
			return
		}
		writeErr(w, http.StatusUnauthorized, "ajan kimliği doğrulanamadı")
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	ws.SetReadLimit(proto.WSReadLimit)
	conn := websocket.NetConn(context.Background(), ws, websocket.MessageBinary)
	sess, err := yamux.Server(conn, yamuxConfig())
	if err != nil {
		conn.Close()
		return
	}
	ac := &AgentConn{Name: name, Local: local, sess: sess, connectedAt: time.Now(), lastSeen: time.Now()}
	h.reg.Set(ac)
	h.codes.Revoke(name) // the install script has done its job
	log.Printf("ajan oturumu açıldı: %s (%s)", name, h.clientIP(r))
	go h.serveSession(ac)
}
