package hub

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drs0me1/transmitter/internal/buildinfo"
)

func getRaw(t *testing.T, c *testClient, path string) (int, http.Header, string) {
	t.Helper()
	resp, err := http.Get(c.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

func issueCode(t *testing.T, h *Hub, c *testClient, name string) (code, token string) {
	t.Helper()
	_, out := c.do("POST", "/api/v1/agents", map[string]string{"name": name})
	return installOf(t, out)["code"].(string), out["token"].(string)
}

func shCheck(t *testing.T, script string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh yok")
	}
	cmd := exec.Command(sh, "-n")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("betik sözdizimi: %v\n%s", err, out)
	}
}

func TestInstallScriptContents(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, tok := issueCode(t, h, c, "w1")
	st, hdr, body := getRaw(t, c, "/install/"+code)
	if st != 200 || !strings.HasPrefix(hdr.Get("Content-Type"), "text/x-shellscript") {
		t.Fatalf("200 + text/x-shellscript bekleniyordu: %d %q", st, hdr.Get("Content-Type"))
	}
	for _, want := range []string{tok, "TRANSMITTER_HUB_URL=wss://hub.test:443", "TRANSMITTER_AGENT_NAME=w1", "TRANSMITTER_HUB_FINGERPRINT=sha256:", "--pinnedpubkey", "https://hub.test:443/dl/"} {
		if !strings.Contains(body, want) {
			t.Fatalf("betikte %q yok", want)
		}
	}
	shCheck(t, body)

	hp := newTestHub(t, Config{TrustedProxy: "127.0.0.1"})
	cp := newTestClient(t, hp)
	code, _ = issueCode(t, hp, cp, "w1")
	_, _, body = getRaw(t, cp, "/install/"+code)
	if strings.Contains(body, "pinnedpubkey") || !strings.Contains(body, "TRANSMITTER_HUB_FINGERPRINT=\n") {
		t.Fatalf("vekil modunda pin olmamalı, parmak izi boş olmalı")
	}
	shCheck(t, body)
}

// The script is piped into sh: the body must be a function called at the
// end (sh parses it whole before any command can eat the stream), sudo must
// ask for a password on the terminal instead of silently falling back to a
// user service, and an earlier user-service install must be migrated.
func TestInstallScriptSystemServiceWithSudoPrompt(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, _ := issueCode(t, h, c, "w1")
	_, _, body := getRaw(t, c, "/install/"+code)
	for _, want := range []string{"sudo -v", "</dev/tty", "systemctl --user disable --now transmitter-agent", "sudo şifresi"} {
		if !strings.Contains(body, want) {
			t.Fatalf("betikte %q yok", want)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(body), `main "$@"`) {
		t.Fatalf("betik main \"$@\" ile bitmeli")
	}
}

func TestInstallScriptHasNoSystemdFallback(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, _ := issueCode(t, h, c, "w1")
	_, _, body := getRaw(t, c, "/install/"+code)
	// pkill -f must be anchored: an unanchored pattern also matches the "sh -c"
	// that runs the script itself and kills it (seen in e2e).
	for _, want := range []string{"nohup", "init yok", "launchctl", "systemctl --user", `pkill -f '^$2 agent'`, "getent group docker", "SupplementaryGroups=docker"} {
		if !strings.Contains(body, want) {
			t.Fatalf("betikte %q dalı yok", want)
		}
	}
}

func TestInstallEnvContents(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, tok := issueCode(t, h, c, "w1")
	st, _, body := getRaw(t, c, "/install/"+code+"/env")
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if st != 200 || len(lines) != 4 || !strings.Contains(body, "TRANSMITTER_TOKEN="+tok) || !strings.HasPrefix(lines[3], "TRANSMITTER_HUB_FINGERPRINT=sha256:") {
		t.Fatalf("env içeriği: %d %q", st, body)
	}
}

func TestInstallUnknownCode404(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	var st int
	var body string
	for i := 0; i < 5; i++ {
		st, _, body = getRaw(t, c, "/install/zzzzzzzzzzzzzzzz")
		if st != 404 || !strings.Contains(body, "kurulum kodu geçersiz") {
			t.Fatalf("404 + Türkçe mesaj bekleniyordu: %d %q", st, body)
		}
	}
	if st, _, _ = getRaw(t, c, "/install/zzzzzzzzzzzzzzzz"); st != 429 {
		t.Fatalf("6. deneme 429 olmalı: %d", st)
	}
}

func writeDist(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	var sums strings.Builder
	for name, content := range files {
		os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755)
		sums.WriteString("0000  " + name + "\n")
	}
	os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums.String()), 0o644)
}

func TestDLAllowlist(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	writeDist(t, h.cfg.DistDir, map[string]string{"transmitter-linux-amd64": "ELF"})
	st, hdr, body := getRaw(t, c, "/dl/transmitter-linux-amd64")
	if st != 200 || body != "ELF" || hdr.Get("X-Transmitter-Version") != buildinfo.Version {
		t.Fatalf("binary sunulmalı: %d %q %q", st, body, hdr.Get("X-Transmitter-Version"))
	}
	if st, _, _ := getRaw(t, c, "/dl/SHA256SUMS"); st != 200 {
		t.Fatalf("SHA256SUMS sunulmalı: %d", st)
	}
	for _, p := range []string{"/dl/x", "/dl/..%2Fgo.mod", "/dl/go.mod"} {
		if st, _, _ := getRaw(t, c, p); st == 200 {
			t.Fatalf("%s sunulmamalı", p)
		}
	}
}

func TestDLUnknownOrMissing404(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	if st, _, _ := getRaw(t, c, "/dl/transmitter-linux-arm64"); st != 404 {
		t.Fatalf("dosya yokken 404 bekleniyordu: %d", st)
	}
}

func TestReadSums(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte("aa  transmitter-linux-amd64\nbb  transmitter-darwin-arm64\n"), 0o644)
	m, err := readSums(dir)
	if err != nil || m["transmitter-linux-amd64"] != "aa" || m["transmitter-darwin-arm64"] != "bb" || len(m) != 2 {
		t.Fatalf("readSums: %v %v", m, err)
	}
	if _, err := readSums(t.TempDir()); err == nil {
		t.Fatal("dosya yokken hata bekleniyordu")
	}
}

func TestInstallPS1Contents(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, tok := issueCode(t, h, c, "w1")
	st, hdr, body := getRaw(t, c, "/install/"+code+".ps1")
	if st != 200 || !strings.HasPrefix(hdr.Get("Content-Type"), "text/plain; charset=utf-8") {
		t.Fatalf("200 + text/plain bekleniyordu: %d %q", st, hdr.Get("Content-Type"))
	}
	pinHex := strings.ToUpper(strings.Repeat("ab", 32))
	for _, want := range []string{
		tok, "TRANSMITTER_HUB_URL=wss://hub.test:443", "TRANSMITTER_AGENT_NAME=w1", "TRANSMITTER_HUB_FINGERPRINT=sha256:",
		"$Pin = '" + pinHex + "'", "ServerCertificateCustomValidationCallback", "https://hub.test:443/dl/", "transmitter-windows-amd64.exe",
		"TRANSMITTER_DIST_DIR", "Administrator", "AMD64", "New-Service", "transmitter-agent", "agent --env", "ProgramData", "ProgramFiles",
		"icacls", "S-1-5-18", "S-1-5-32-544", "sc.exe failure", "Start-Service", "Kuruldu: $Name",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("betikte %q yok", want)
		}
	}
	if strings.Contains(body, "{{") || strings.Contains(body, "<no value>") {
		t.Fatalf("şablon kalıntısı var")
	}
	// No dist dir in the test hub: the expected hash must be empty so the
	// script fails with the TRANSMITTER_DIST_DIR hint instead of a bad compare.
	if !strings.Contains(body, "$Want = ''") {
		t.Fatalf("dist yokken $Want boş olmalı")
	}
	// exit would close the admin window the user pasted into; errors must throw.
	if strings.Contains(body, "exit 1") {
		t.Fatalf("betik exit kullanmamalı (pencere kapanır)")
	}

	hp := newTestHub(t, Config{TrustedProxy: "127.0.0.1"})
	cp := newTestClient(t, hp)
	code, _ = issueCode(t, hp, cp, "w1")
	_, _, body = getRaw(t, cp, "/install/"+code+".ps1")
	if !strings.Contains(body, "$Pin = ''") || !strings.Contains(body, "'TRANSMITTER_HUB_FINGERPRINT='") {
		t.Fatalf("vekil modunda pin ve parmak izi boş olmalı")
	}
}

func TestInstallPS1UnknownCode404(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	st, _, body := getRaw(t, c, "/install/zzzzzzzzzzzzzzzz.ps1")
	if st != 404 || !strings.Contains(body, "kurulum kodu geçersiz") {
		t.Fatalf("404 + Türkçe mesaj bekleniyordu: %d %q", st, body)
	}
}

// Agents keep the pushed hub address list in a state directory; every
// install path must set it up.
func TestInstallScriptStateDir(t *testing.T) {
	h := newTestHub(t, Config{})
	c := newTestClient(t, h)
	code, _ := issueCode(t, h, c, "w1")
	_, _, body := getRaw(t, c, "/install/"+code)
	for _, want := range []string{"StateDirectory=transmitter-agent", "TRANSMITTER_STATE_DIR=/var/lib/transmitter-agent", "TRANSMITTER_STATE_DIR=%h/.local/state/transmitter", "<key>TRANSMITTER_STATE_DIR</key>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("sh betiğinde %q yok", want)
		}
	}
	shCheck(t, body)
	_, _, ps1 := getRaw(t, c, "/install/"+code+".ps1")
	if !strings.Contains(ps1, "TRANSMITTER_STATE_DIR=") {
		t.Fatal("ps1 betiğinde TRANSMITTER_STATE_DIR yok")
	}
}
