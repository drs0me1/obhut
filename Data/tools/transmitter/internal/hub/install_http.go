package hub

import (
	"bufio"
	"embed"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/drs0me1/transmitter/internal/buildinfo"
)

//go:embed install_templates/*.tmpl
var installFS embed.FS

var installTmpl = template.Must(template.ParseFS(installFS, "install_templates/*.tmpl"))

// distFiles is the only set of names /dl serves.
var distFiles = []string{"transmitter-linux-amd64", "transmitter-linux-arm64", "transmitter-darwin-arm64", "transmitter-windows-amd64.exe", "SHA256SUMS"}

// installData feeds the install script and env templates. PinHex is the
// hub certificate's SHA-256 (uppercase hex, no prefix) when agents pin it, else "".
type installData struct {
	HubURL, HTTPSURL, Name, Token, Fingerprint, CurlFlags, Version string
	PinHex, PinSource                                              string
	Sums                                                           map[string]string
}

// txPinSource is the C# helper the Windows bootstrap and install.ps1 compile
// with Add-Type: an HttpClient whose certificate check is "SHA-256 of the
// certificate equals pin" (or the normal CA check when pin is empty). C#
// rather than a PowerShell scriptblock because PowerShell 5.1 cannot run a
// scriptblock on the thread-pool thread the callback fires on. It is
// embedded in a single-quoted PowerShell string, so it must not contain '.
const txPinSource = `using System;using System.Net.Http;using System.Security.Cryptography;` +
	`public static class TxPin{public static HttpClient Client(string pin){var h=new HttpClientHandler();` +
	`if(!string.IsNullOrEmpty(pin)){h.ServerCertificateCustomValidationCallback=(req,cert,chain,err)=>{` +
	`using(var sha=SHA256.Create()){return BitConverter.ToString(sha.ComputeHash(cert.RawData)).Replace("-","").Equals(pin,StringComparison.OrdinalIgnoreCase);}};}` +
	`return new HttpClient(h);}}`

// pinHex is the certificate fingerprint agents pin, in the form the
// PowerShell helper compares against; "" when agents see a CA certificate.
func (h *Hub) pinHex() string {
	if !h.pinsOwnCert() {
		return ""
	}
	return strings.ToUpper(strings.TrimPrefix(h.fp, "sha256:"))
}

// readSums parses "<hex>  <name>" lines of DistDir/SHA256SUMS.
func readSums(dir string) (map[string]string, error) {
	f, err := os.Open(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 {
			out[strings.TrimPrefix(fields[1], "*")] = fields[0]
		}
	}
	return out, sc.Err()
}

func (h *Hub) installData(e installEntry) installData {
	sums, _ := readSums(h.cfg.DistDir) // missing dist: the script explains it
	ip, _, _ := h.reach.snapshot()
	hubURL, _ := h.hubURL(ip)
	return installData{
		HubURL: hubURL, HTTPSURL: h.httpsURL(),
		Name: e.Agent, Token: e.Token, Fingerprint: h.agentFingerprint(), CurlFlags: h.curlFlags(),
		PinHex: h.pinHex(), PinSource: txPinSource,
		Version: buildinfo.Version, Sums: sums,
	}
}

// lookupInstall resolves the code in the path; unknown codes are rate-limited
// per client like failed agent logins.
func (h *Hub) lookupInstall(w http.ResponseWriter, r *http.Request, code string) (installEntry, bool) {
	e, ok := h.codes.Lookup(code)
	if ok {
		return e, true
	}
	if !h.limiter.Allow("install:" + h.clientIP(r)) {
		http.Error(w, "çok fazla deneme; bir dakika bekleyin", http.StatusTooManyRequests)
		return installEntry{}, false
	}
	http.Error(w, "kurulum kodu geçersiz ya da süresi dolmuş; panelden yeni komut üretin", http.StatusNotFound)
	return installEntry{}, false
}

// handleInstallScript serves /install/{code} (POSIX sh) and
// /install/{code}.ps1 (PowerShell); the mux cannot express the suffix.
func (h *Hub) handleInstallScript(w http.ResponseWriter, r *http.Request) {
	code, ps1 := strings.CutSuffix(r.PathValue("code"), ".ps1")
	e, ok := h.lookupInstall(w, r, code)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if ps1 {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		installTmpl.ExecuteTemplate(w, "install.ps1.tmpl", h.installData(e))
		return
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	installTmpl.ExecuteTemplate(w, "install.sh.tmpl", h.installData(e))
}

func (h *Hub) handleInstallEnv(w http.ResponseWriter, r *http.Request) {
	e, ok := h.lookupInstall(w, r, r.PathValue("code"))
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	installTmpl.ExecuteTemplate(w, "agent.env.tmpl", h.installData(e))
}

// handleDL serves agent binaries from DistDir; only allow-listed names.
func (h *Hub) handleDL(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	allowed := false
	for _, f := range distFiles {
		allowed = allowed || f == name
	}
	if !allowed {
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(filepath.Join(h.cfg.DistDir, name)); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Transmitter-Version", buildinfo.Version)
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, filepath.Join(h.cfg.DistDir, name))
}
