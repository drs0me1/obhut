package hub

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/drs0me1/transmitter/internal/proto"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Hub migration ("Hub'ı taşı"), pull mode: the panel issues a one-time token,
// the new server runs `curl …/migrate/<token> | sh`, the script pulls the
// identity bundle (state.json + TLS material), starts a hub and reports back.
// While a migration is active the old hub is read-only so the bundle cannot
// drift from the live state. The record lives in its own file so state.json
// stays byte-identical to what the bundle carries.

const (
	migIssued     = "issued"      // token minted, waiting for the script
	migBundleSent = "bundle_sent" // bundle downloaded, token burnt for bundle
	migReady      = "ready"       // new hub reported healthy
	migMoved      = "moved"       // DNS points at the target and new hub is ready
)

const (
	migTokenTTL  = 30 * time.Minute // from start until the bundle is pulled
	migReportTTL = 2 * time.Hour    // after the bundle, how long reports are accepted
)

// migrateReport is what the script on the new server posts back.
type migrateReport struct {
	Phase            string    `json:"phase"` // "ready" | "error"
	Version          string    `json:"version,omitempty"`
	AgentsRegistered int       `json:"agents_registered"`
	Rules            int       `json:"rules"`
	AgentsOnline     int       `json:"agents_online"`
	Error            string    `json:"error,omitempty"`
	At               time.Time `json:"at"`
}

type migrationRecord struct {
	Target    string          `json:"target"`
	Port      int             `json:"port"`
	Mode      string          `json:"mode"` // "direct" | "proxy"
	TokenHash string          `json:"token_hash"`
	Phase     string          `json:"phase"`
	StartedAt time.Time       `json:"started_at"`
	Expires   time.Time       `json:"expires"`
	BundleAt  *time.Time      `json:"bundle_at,omitempty"`
	Agents    int             `json:"agents"` // counts at bundle time
	Rules     int             `json:"rules"`
	Report    *migrateReport  `json:"report,omitempty"`
	Addrs     []proto.HubAddr `json:"addrs,omitempty"`      // list pushed to agents when ready
	AddrsSent int             `json:"addrs_sent,omitempty"` // agents the list was sent to
}

type dnsState struct {
	Domain    string    `json:"domain,omitempty"`
	IPs       []string  `json:"ips"`
	Error     string    `json:"error,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	OnTarget  bool      `json:"on_target"`
}

type migration struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
	rec  *migrationRecord
	dns  dnsState
}

var errReadOnly = errors.New("taşıma sürüyor: hub salt-okunur; değişiklik için taşımayı iptal edin")

func newMigration(dataDir string, now func() time.Time) *migration {
	m := &migration{path: filepath.Join(dataDir, "migration.json"), now: now}
	if b, err := os.ReadFile(m.path); err == nil {
		var rec migrationRecord
		if json.Unmarshal(b, &rec) == nil && rec.TokenHash != "" {
			m.rec = &rec
		}
	}
	return m
}

func (m *migration) save() error {
	if m.rec == nil {
		err := os.Remove(m.path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	b, err := json.MarshalIndent(m.rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}

// expire drops a record whose token was never used in time. Caller holds mu.
func (m *migration) expire() {
	if m.rec != nil && m.rec.Phase == migIssued && !m.now().Before(m.rec.Expires) {
		m.rec = nil
		m.save()
	}
}

// readOnly reports whether writes to agents/rules/password must be refused.
func (m *migration) readOnly() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expire()
	return m.rec != nil
}

// start mints the one-time token and makes the hub read-only.
func (m *migration) start(target string, port int, mode string) (string, *migrationRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expire()
	if m.rec != nil {
		return "", nil, errors.New("zaten bir taşıma sürüyor; önce iptal edin")
	}
	tok := NewToken()
	now := m.now()
	m.rec = &migrationRecord{Target: target, Port: port, Mode: mode, TokenHash: HashToken(tok), Phase: migIssued, StartedAt: now, Expires: now.Add(migTokenTTL)}
	m.dns = dnsState{}
	if err := m.save(); err != nil {
		m.rec = nil
		return "", nil, err
	}
	cp := *m.rec
	return tok, &cp, nil
}

// lookup validates a token for the script or bundle (issued phase only) or
// for a report (any phase after issue, within the report window).
func (m *migration) lookup(token string, forReport bool) (*migrationRecord, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expire()
	if m.rec == nil || !TokenMatches(token, m.rec.TokenHash) {
		return nil, false
	}
	now := m.now()
	switch {
	case m.rec.Phase == migIssued:
		if !now.Before(m.rec.Expires) {
			return nil, false
		}
	case forReport && m.rec.BundleAt != nil && now.Before(m.rec.BundleAt.Add(migReportTTL)):
	default:
		return nil, false
	}
	cp := *m.rec
	return &cp, true
}

// markBundle burns the token for further bundle downloads and records the
// counts the new hub must match.
func (m *migration) markBundle(agents, rules int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rec == nil || m.rec.Phase != migIssued {
		return errors.New("paket zaten indirildi")
	}
	now := m.now()
	m.rec.Phase, m.rec.BundleAt, m.rec.Agents, m.rec.Rules = migBundleSent, &now, agents, rules
	return m.save()
}

func (m *migration) report(rep migrateReport) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rec == nil {
		return errors.New("taşıma yok")
	}
	rep.At = m.now()
	m.rec.Report = &rep
	if rep.Phase == "ready" && m.rec.Phase == migBundleSent {
		m.rec.Phase = migReady
	}
	m.updatePhaseLocked()
	return m.save()
}

func (m *migration) cancel() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rec = nil
	m.dns = dnsState{}
	return m.save()
}

// updatePhaseLocked promotes ready → moved once DNS points at the target.
func (m *migration) updatePhaseLocked() {
	if m.rec != nil && m.rec.Phase == migReady && m.dns.OnTarget {
		m.rec.Phase = migMoved
	}
}

// setDNS stores the latest resolution of the hub's domain.
func (m *migration) setDNS(st dnsState) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dns = st
	if m.rec != nil {
		m.dns.OnTarget = ipsContain(st.IPs, m.rec.Target)
		before := m.rec.Phase
		m.updatePhaseLocked()
		if m.rec.Phase != before {
			m.save()
		}
	}
}

// migrationStatus is the panel view.
type migrationStatus struct {
	Active       bool           `json:"active"`
	Phase        string         `json:"phase,omitempty"`
	Target       string         `json:"target,omitempty"`
	Port         int            `json:"port,omitempty"`
	Mode         string         `json:"mode,omitempty"`
	StartedAt    *time.Time     `json:"started_at,omitempty"`
	Expires      *time.Time     `json:"expires,omitempty"`
	BundleAt     *time.Time     `json:"bundle_at,omitempty"`
	Agents       int            `json:"agents"`
	Rules        int            `json:"rules"`
	Report       *migrateReport `json:"report,omitempty"`
	CountsMatch  *bool          `json:"counts_match,omitempty"`
	DNS          dnsState       `json:"dns"`
	NextStep     string         `json:"next_step,omitempty"`
	AddrsSent    int            `json:"addrs_sent"`    // agents the fallback list was sent to
	AddrsAcked   int            `json:"addrs_acked"`   // agents that confirmed it
	AgentsOnline int            `json:"agents_online"` // remote agents online now
}

func (m *migration) status(domain string) migrationStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expire()
	st := migrationStatus{DNS: m.dns}
	st.DNS.Domain = domain
	if m.rec == nil {
		return st
	}
	r := m.rec
	st.Active, st.Phase, st.Target, st.Port, st.Mode = true, r.Phase, r.Target, r.Port, r.Mode
	s, e := r.StartedAt, r.Expires
	st.StartedAt, st.Expires, st.BundleAt = &s, &e, r.BundleAt
	st.Agents, st.Rules, st.Report = r.Agents, r.Rules, r.Report
	st.AddrsSent = r.AddrsSent
	if r.Report != nil && r.Report.Phase == "ready" {
		match := r.Report.AgentsRegistered == r.Agents && r.Report.Rules == r.Rules
		st.CountsMatch = &match
	}
	switch r.Phase {
	case migIssued:
		st.NextStep = "Komutu yeni sunucuda çalıştırın. Komut " + e.Format("15:04") + " saatine kadar geçerli."
	case migBundleSent:
		st.NextStep = "Paket indirildi; yeni hub'ın sağlık raporu bekleniyor."
	case migReady:
		if domain == "" {
			st.NextStep = fmt.Sprintf("Yeni hub hazır. Alan adı yok: ajanların TRANSMITTER_HUB_URL değerini wss://%s:%d olarak güncelleyin.", r.Target, r.Port)
		} else {
			st.NextStep = fmt.Sprintf("Yeni hub hazır. %s için A kaydını %s adresine çevirin; hub çözümü izliyor.", domain, r.Target)
		}
		if r.Mode == "proxy" {
			st.NextStep += " Vekil modunda ajanlara giden yedek adres yalnızca alan adıdır; DNS'i çevirmeden eski hub'ı kapatmayın."
		}
	case migMoved:
		st.NextStep = "Taşındı: alan adı yeni sunucuya çözülüyor. Ajanlar yeni hub'da görünmeye başlayınca eski hub'ı durdurabilirsiniz."
	}
	return st
}

func ipsContain(ips []string, target string) bool {
	for _, ip := range ips {
		if ip == target {
			return true
		}
	}
	return false
}

// domainOf extracts the host name from the hub URL; "" when it is an IP.
func domainOf(hubURL string) string {
	u, err := url.Parse(hubURL)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	if host == "" || net.ParseIP(host) != nil || strings.Contains(host, "<") {
		return ""
	}
	return host
}

// migrateCheck is one verification row in the panel.
type migrateCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

// hubSideChecks is what the old hub can verify about the target by itself.
func hubSideChecks(ctx context.Context, target string, port int, domain string, resolve func(context.Context, string) ([]string, error), dial func(context.Context, string) error) []migrateCheck {
	var out []migrateCheck
	if net.ParseIP(target) == nil {
		ips, err := resolve(ctx, target)
		if err != nil || len(ips) == 0 {
			out = append(out, migrateCheck{Name: "Hedef adres", OK: false, Detail: "çözülemedi: " + target, Hint: "IP adresi girin ya da DNS kaydını kontrol edin."})
			return out
		}
		out = append(out, migrateCheck{Name: "Hedef adres", OK: true, Detail: target + " → " + strings.Join(ips, ", ")})
	}
	for _, p := range uniquePorts(22, 443, 8443, port) {
		addr := net.JoinHostPort(target, strconv.Itoa(p))
		err := dial(ctx, addr)
		c := migrateCheck{Name: "TCP " + strconv.Itoa(p), OK: err == nil, Detail: "açık"}
		if err != nil {
			c.Detail = "kapalı ya da yanıt yok"
			switch p {
			case 22:
				c.Hint = "SSH kapalıysa betiği konsoldan çalıştırın; taşıma için SSH şart değil."
				c.OK = true // informational
			case 443:
				c.Hint = "443 henüz dinlenmiyor olabilir; betik hub'ı kurduktan sonra açılır. Güvenlik duvarında 443 girişine izin verin."
				c.OK = true
			default:
				c.Hint = "Kurulumdan sonra bu portun dışa açık olması gerekmez."
				c.OK = true
			}
		}
		out = append(out, c)
	}
	if domain != "" {
		ips, err := resolve(ctx, domain)
		switch {
		case err != nil:
			out = append(out, migrateCheck{Name: "Alan adı " + domain, OK: false, Detail: "çözülemedi: " + err.Error()})
		case ipsContain(ips, target):
			out = append(out, migrateCheck{Name: "Alan adı " + domain, OK: true, Detail: "zaten hedefe çözülüyor (" + strings.Join(ips, ", ") + ")", Hint: "Ajanlar DNS'e göre şimdiden hedefe gidiyor olabilir; eski hub kesintisiz devam eder."})
		default:
			out = append(out, migrateCheck{Name: "Alan adı " + domain, OK: true, Detail: "şu an " + strings.Join(ips, ", ") + " adresine çözülüyor", Hint: "Yeni hub hazır olduğunda A kaydını " + target + " yapın."})
		}
	} else {
		out = append(out, migrateCheck{Name: "Alan adı", OK: true, Detail: "yok (hub IP ile adresleniyor)", Hint: "Taşıma sonrası her ajanda TRANSMITTER_HUB_URL elle güncellenmeli. Alan adı almak bunu DNS değişikliğine indirger."})
	}
	return out
}

func uniquePorts(ps ...int) []int {
	seen := map[int]bool{}
	var out []int
	for _, p := range ps {
		if p > 0 && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func resolveHost(ctx context.Context, host string) ([]string, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.IP.String())
	}
	return out, nil
}

func dialTCP(ctx context.Context, addr string) error {
	dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(dctx, "tcp", addr)
	if err != nil {
		return err
	}
	return c.Close()
}

// bundleFiles lists what moves: the state file, the own TLS pair and the ACME
// cache (so the new hub can present the Let's Encrypt certificate before DNS
// flips). Missing optional files are skipped.
func bundleFiles(dataDir string) ([]string, error) {
	var files []string
	if _, err := os.Stat(filepath.Join(dataDir, "state.json")); err != nil {
		return nil, fmt.Errorf("state.json yok: %w", err)
	}
	files = append(files, "state.json")
	for _, f := range []string{"tls/cert.pem", "tls/key.pem"} {
		if _, err := os.Stat(filepath.Join(dataDir, f)); err == nil {
			files = append(files, f)
		}
	}
	filepath.WalkDir(filepath.Join(dataDir, "acme"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dataDir, p)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, nil
}

// writeBundle streams a tar.gz of bundleFiles to w. Private material gets
// mode 0600 so the extracted tree is safe even with a loose umask.
func writeBundle(w io.Writer, dataDir string) error {
	files, err := bundleFiles(dataDir)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dataDir, f))
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: f, Mode: 0o600, Size: int64(len(b)), ModTime: time.Now(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := tw.Write(b); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// dnsWatch resolves the hub's domain while a migration is active so the panel
// can tell when the A record has been flipped.
func (h *Hub) dnsWatch(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if h.migration.readOnly() {
			domain := h.domain()
			if domain != "" {
				cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				ips, err := resolveHost(cctx, domain)
				cancel()
				st := dnsState{Domain: domain, IPs: ips, CheckedAt: time.Now()}
				if err != nil {
					st.Error = err.Error()
				}
				if st.IPs == nil {
					st.IPs = []string{}
				}
				h.migration.setDNS(st)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// domain is the host name agents dial, "" when the hub is addressed by IP.
func (h *Hub) domain() string {
	if h.cfg.Domain != "" {
		return h.cfg.Domain
	}
	ip, _, _ := h.reach.snapshot()
	u, _ := h.hubURL(ip)
	return domainOf(u)
}

// addrs is the list pushed for the active migration ("" when none yet).
func (m *migration) addrs() []proto.HubAddr {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rec == nil {
		return nil
	}
	return append([]proto.HubAddr(nil), m.rec.Addrs...)
}

// readyUnpushed returns a copy of the record when the new hub is ready and
// the address list has not been pushed yet.
func (m *migration) readyUnpushed() (migrationRecord, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rec == nil || m.rec.Phase != migReady || len(m.rec.Addrs) > 0 {
		return migrationRecord{}, false
	}
	return *m.rec, true
}

func (m *migration) markAddrsPushed(addrs []proto.HubAddr, sent int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rec == nil {
		return nil
	}
	m.rec.Addrs, m.rec.AddrsSent = addrs, sent
	return m.save()
}
