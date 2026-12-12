package hub

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/drs0me1/transmitter/internal/buildinfo"
)

// writable refuses state changes while a migration is active.
func (h *Hub) writable(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.migration.readOnly() {
			writeErr(w, http.StatusLocked, errReadOnly.Error())
			return
		}
		fn(w, r)
	}
}

type migrateTargetIn struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	Mode string `json:"mode"`
}

func (in *migrateTargetIn) normalize() error {
	in.Host = strings.TrimSpace(in.Host)
	if in.Host == "" || strings.ContainsAny(in.Host, " /:'\"") {
		return errors.New("hedef IP ya da sunucu adı girin")
	}
	if in.Port == 0 {
		in.Port = 443
	}
	if in.Port < 1 || in.Port > 65535 {
		return errors.New("geçersiz port")
	}
	switch in.Mode {
	case "", "direct":
		in.Mode = "direct"
	case "proxy":
	default:
		return errors.New("mod direct ya da proxy olmalı")
	}
	return nil
}

// handleMigrateCheck runs the hub-side verification rows.
func (h *Hub) handleMigrateCheck(w http.ResponseWriter, r *http.Request) {
	var in migrateTargetIn
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek")
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	checks := hubSideChecks(ctx, in.Host, in.Port, h.domain(), resolveHost, dialTCP)
	if ip, _, _ := h.reach.snapshot(); ip != "" && ip == in.Host {
		checks = append([]migrateCheck{{Name: "Hedef", OK: false, Detail: "hedef bu hub'ın kendi kamu IP'si", Hint: "Taşıma başka bir sunucuya yapılır."}}, checks...)
	}
	allOK := true
	for _, c := range checks {
		allOK = allOK && c.OK
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": allOK, "checks": checks, "mode": in.Mode})
}

// handleMigrateStart mints the token, freezes writes and returns the command.
func (h *Hub) handleMigrateStart(w http.ResponseWriter, r *http.Request) {
	var in migrateTargetIn
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz istek")
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := bundleFiles(h.cfg.DataDir); err != nil {
		writeErr(w, http.StatusInternalServerError, "paket hazırlanamadı: "+err.Error())
		return
	}
	tok, rec, err := h.migration.start(in.Host, in.Port, in.Mode)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	log.Printf("taşıma başladı: hedef %s:%d (%s); hub salt-okunur", rec.Target, rec.Port, rec.Mode)
	writeJSON(w, http.StatusCreated, map[string]any{
		"command": "curl " + h.curlFlags() + " " + h.httpsURL() + "/migrate/" + tok + " | sh",
		"expires": rec.Expires, "status": h.migrationStatus(),
	})
}

func (h *Hub) handleMigrateStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.migrationStatus())
}

func (h *Hub) handleMigrateCancel(w http.ResponseWriter, r *http.Request) {
	if err := h.migration.cancel(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("taşıma kapatıldı; hub yeniden yazılabilir")
	// Take the migration list back: agents return to the stored list (possibly empty).
	h.pushHubAddrs(h.currentHubAddrs())
	w.WriteHeader(http.StatusNoContent)
}

// lookupMigrate resolves the token in the path with the same rate limit as
// unknown install codes.
func (h *Hub) lookupMigrate(w http.ResponseWriter, r *http.Request, forReport bool) (*migrationRecord, bool) {
	rec, ok := h.migration.lookup(r.PathValue("token"), forReport)
	if ok {
		return rec, true
	}
	if !h.limiter.Allow("migrate:" + h.clientIP(r)) {
		http.Error(w, "çok fazla deneme; bir dakika bekleyin", http.StatusTooManyRequests)
		return nil, false
	}
	http.Error(w, "taşıma kodu geçersiz, kullanılmış ya da süresi dolmuş; panelden yeni komut üretin", http.StatusNotFound)
	return nil, false
}

// migrateData feeds migrate.sh.tmpl.
type migrateData struct {
	OldURL, Token, Mode, Target string
	Port                        int
	Image, Domain, PublicURL    string
	CurlFlags, Version          string
	Sums                        map[string]string
}

func (h *Hub) handleMigrateScript(w http.ResponseWriter, r *http.Request) {
	rec, ok := h.lookupMigrate(w, r, false)
	if !ok {
		return
	}
	sums, _ := readSums(h.cfg.DistDir)
	ip, _, _ := h.reach.snapshot()
	publicURL, src := h.hubURL(ip)
	if src != "config" {
		publicURL = ""
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	installTmpl.ExecuteTemplate(w, "migrate.sh.tmpl", migrateData{
		OldURL: h.httpsURL(), Token: r.PathValue("token"), Mode: rec.Mode, Target: rec.Target, Port: rec.Port,
		Image: h.cfg.Image, Domain: h.domain(), PublicURL: publicURL,
		CurlFlags: h.curlFlags(), Version: buildinfo.Version, Sums: sums,
	})
}

// handleMigrateBundle streams the identity bundle once.
func (h *Hub) handleMigrateBundle(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.lookupMigrate(w, r, false); !ok {
		return
	}
	var agents, rules int
	h.store.View(func(st *State) { agents, rules = len(st.Agents), len(st.Rules) })
	if err := h.migration.markBundle(agents, rules); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="transmitter-bundle.tgz"`)
	if err := writeBundle(w, h.cfg.DataDir); err != nil {
		log.Printf("taşıma paketi yazılamadı: %v", err)
		return
	}
	log.Printf("taşıma paketi indirildi (%s): %d ajan, %d kural", h.clientIP(r), agents, rules)
}

func (h *Hub) handleMigrateReport(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.lookupMigrate(w, r, true); !ok {
		return
	}
	var rep migrateReport
	if err := readJSON(r, &rep); err != nil || (rep.Phase != "ready" && rep.Phase != "error") {
		http.Error(w, "geçersiz rapor", http.StatusBadRequest)
		return
	}
	if err := h.migration.report(rep); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	log.Printf("yeni hub raporu (%s): %s sürüm %s, %d ajan, %d kural %s", h.clientIP(r), rep.Phase, rep.Version, rep.AgentsRegistered, rep.Rules, rep.Error)
	if rec, ok := h.migration.readyUnpushed(); ok {
		// The new hub is up: hand every connected agent its address as a fallback.
		addrs := h.migrationAddrs(&rec)
		sent := h.pushHubAddrs(addrs)
		if err := h.migration.markAddrsPushed(addrs, sent); err != nil {
			log.Printf("taşıma: adres listesi kaydedilemedi: %v", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleHealth answers only loopback callers (the migration script on the new
// server) with version and counts; anyone else gets 404.
func (h *Hub) handleHealth(w http.ResponseWriter, r *http.Request) {
	// Behind a trusted reverse proxy every peer is 127.0.0.1; judge the real client.
	if ip := net.ParseIP(h.clientIP(r)); ip == nil || !ip.IsLoopback() {
		http.NotFound(w, r)
		return
	}
	var agents, rules int
	h.store.View(func(st *State) { agents, rules = len(st.Agents), len(st.Rules) })
	_, _, online := h.reg.RemoteStats()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": buildinfo.Version, "agents_registered": agents, "rules": rules, "agents_online": online, "listen_port": strconv.Itoa(h.port)})
}
