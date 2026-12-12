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
)

var errAgentNotFound = errors.New("ajan bulunamadı")

// agentRoutes is what the agents' listener serves: the agent connection, the
// install scripts and the agent programs. Everything else is 404.
func (h *Hub) agentRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/agent/connect", h.handleAgentConnect)
	mux.HandleFunc("GET /install/{code}", h.handleInstallScript)
	mux.HandleFunc("GET /install/{code}/env", h.handleInstallEnv)
	mux.HandleFunc("GET /dl/{file}", h.handleDL)
	return secureHeaders(mux)
}

// manageRoutes is the management API on the Unix socket. There is no login:
// only a process that can open the socket (root: Obhut's Konsol backend) gets here.
func (h *Hub) manageRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", h.handleStatus)
	mux.HandleFunc("GET /api/v1/agents", h.handleAgents)
	mux.HandleFunc("POST /api/v1/agents", h.handleCreateAgent)
	mux.HandleFunc("DELETE /api/v1/agents/{name}", h.handleDeleteAgent)
	mux.HandleFunc("POST /api/v1/agents/{name}/install", h.handleReinstallAgent)
	mux.HandleFunc("PUT /api/v1/agents/{name}/label", h.handleAgentLabel)
	mux.HandleFunc("POST /api/v1/agents/{name}/probe", h.handleProbeAgent)
	mux.HandleFunc("POST /api/v1/agents/{name}/scan", h.handleScanAgent)
	mux.HandleFunc("GET /api/v1/rules", h.handleRules)
	mux.HandleFunc("POST /api/v1/rules", h.handleCreateRule)
	mux.HandleFunc("PUT /api/v1/rules/{id}", h.handleUpdateRule)
	mux.HandleFunc("DELETE /api/v1/rules/{id}", h.handleDeleteRule)
	return secureHeaders(mux)
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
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

// clientIP is the peer address.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// --- status / agents ----------------------------------------------------

func (h *Hub) handleStatus(w http.ResponseWriter, r *http.Request) {
	var registered int
	h.store.View(func(st *State) { registered = len(st.Agents) })
	_, _, onlineRemote := h.reg.RemoteStats()
	writeJSON(w, http.StatusOK, map[string]any{
		"version": buildinfo.Version, "hub_url": h.hubURL(), "fingerprint": h.fp, "started_at": h.startedAt,
		"dist_available": h.distAvailable(), "agents_registered": registered, "agents_online": onlineRemote,
		"server_agent": ServerAgent, "server_targets": append([]string{}, h.cfg.ServerTargets...),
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
	infos := h.reg.Infos(recs)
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
		known := false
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
	if in.Name == ServerAgent {
		writeErr(w, http.StatusBadRequest, "bu ad sunucunun kendisine ayrılmış")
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
	Windows   string    `json:"windows"`
}

// curlFlags pins the hub's own certificate.
func (h *Hub) curlFlags() string { return "-fsSLk --pinnedpubkey '" + h.pin + "'" }

// windowsCommand is pasted into an administrator PowerShell. The pin must be
// set before anything can be fetched, so a one-line bootstrap compiles
// txPinSource and fetches the script through the pinned client.
func (h *Hub) windowsCommand(base string) string {
	url := base + ".ps1"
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
	}
}

// agentIssued is the response for a freshly created or reinstalled agent:
// the token is returned exactly once; only its hash is stored. The address
// and fingerprint are what the agent's env file needs.
func (h *Hub) agentIssued(name, tok string) map[string]any {
	e := h.codes.Issue(name, tok)
	return map[string]any{"name": name, "token": tok, "hub_url": h.hubURL(), "fingerprint": h.fp, "install": h.installCommands(e)}
}

// handleReinstallAgent mints a new token (the hub keeps only hashes, so a new
// install script needs one). The old token stays valid for tokenGrace or until
// the new one first connects; the live session is left alone, and the new
// agent connecting under the same name replaces it (Registry.Set).
func (h *Hub) handleReinstallAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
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
	if ac := h.reg.Get(name); ac != nil {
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
		v.TargetOnline = live[r.TargetAgent] != nil || r.TargetAgent == ServerAgent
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
		if err := normalizeRule(st, h.cfg.ServerTargets, &in); err != nil {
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
				if err := normalizeRule(st, h.cfg.ServerTargets, &in); err != nil {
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

func (h *Hub) authenticateAgent(r *http.Request) (name string, ok bool) {
	name = r.Header.Get("X-Agent-Name")
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if name == "" || tok == "" || !ValidAgentName(name) {
		return "", false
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
	return name, ok
}

func (h *Hub) handleAgentConnect(w http.ResponseWriter, r *http.Request) {
	name, ok := h.authenticateAgent(r)
	if !ok {
		if !h.limiter.Allow("agent:" + clientIP(r)) {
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
	ac := &AgentConn{Name: name, sess: sess, connectedAt: time.Now(), lastSeen: time.Now()}
	h.reg.Set(ac)
	h.codes.Revoke(name) // the install script has done its job
	log.Printf("ajan oturumu açıldı: %s (%s)", name, clientIP(r))
	go h.serveSession(ac)
}
