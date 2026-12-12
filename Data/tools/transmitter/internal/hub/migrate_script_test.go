package hub

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// renderMigrateScript renders migrate.sh.tmpl in proxy mode with a binary on
// offer and returns the script body without the trailing main call, so a test
// can source it and run one function.
func renderMigrateScript(t *testing.T, sums map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := installTmpl.ExecuteTemplate(&buf, "migrate.sh.tmpl", migrateData{
		OldURL: "https://old.example:443", Token: "tok", Mode: "proxy", Target: "10.0.0.9", Port: 8443,
		Image: "ghcr.io/x/transmitter:1", CurlFlags: "-fsSL", Version: "test", Sums: sums,
	}); err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(buf.String(), "\nmain \"$@\"\n", "\n", 1)
	if strings.Contains(body, "\nmain \"$@\"") {
		t.Fatal("main çağrısı kaldırılamadı")
	}
	return body
}

// runChecks sources the script with a controlled PATH (only the stub dir and
// the base system dirs) and runs checks; returns combined output plus RUNTIME.
func runChecks(t *testing.T, script, stubDir string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "migrate.sh")
	if err := os.WriteFile(path, []byte(script+"\nchecks\nprintf 'RUNTIME=%s\\n' \"$RUNTIME\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", path)
	cmd.Env = []string{"HOME=" + dir, "PATH=" + stubDir + ":/usr/bin:/bin:/usr/sbin:/sbin"}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// stubDir holds a uname that reports Linux (the script refuses other hosts)
// and, when pullExit >= 0, a podman whose pull exits with that code and logs
// the image it was asked for.
func stubDir(t *testing.T, pullExit int) string {
	t.Helper()
	dir := t.TempDir()
	uname := "#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; *) exec /usr/bin/uname \"$@\" ;; esac\n"
	if err := os.WriteFile(filepath.Join(dir, "uname"), []byte(uname), 0o755); err != nil {
		t.Fatal(err)
	}
	if pullExit >= 0 {
		stub := "#!/bin/sh\ncase \"$1\" in pull) echo \"pull $2\" >>\"$0.log\"; exit " + string(rune('0'+pullExit)) + " ;; esac\nexit 0\n"
		if err := os.WriteFile(filepath.Join(dir, "podman"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestMigrateScriptFallsBackToBinaryWhenImagePullFails(t *testing.T) {
	script := renderMigrateScript(t, map[string]string{"transmitter-linux-amd64": "00", "transmitter-linux-arm64": "01"})
	stub := stubDir(t, 1)
	out, err := runChecks(t, script, stub)
	if err != nil {
		t.Fatalf("checks başarısız olmamalı: %v\n%s", err, out)
	}
	if !strings.Contains(out, "RUNTIME=binary") || !strings.Contains(out, "binary modu") {
		t.Fatalf("imaj çekilemeyince binary moduna düşmeli:\n%s", out)
	}
	if !strings.Contains(out, "ghcr.io/x/transmitter:1") {
		t.Fatalf("uyarı çekilemeyen imajı adlandırmalı:\n%s", out)
	}
	if log, _ := os.ReadFile(filepath.Join(stub, "podman.log")); !strings.Contains(string(log), "pull ghcr.io/x/transmitter:1") {
		t.Fatalf("imaj kontroller sırasında çekilmeli, log: %q", log)
	}
}

func TestMigrateScriptKeepsContainerWhenImagePulls(t *testing.T) {
	script := renderMigrateScript(t, map[string]string{"transmitter-linux-amd64": "00"})
	out, err := runChecks(t, script, stubDir(t, 0))
	if err != nil {
		t.Fatalf("checks başarısız olmamalı: %v\n%s", err, out)
	}
	if !strings.Contains(out, "RUNTIME=podman") || !strings.Contains(out, "konteyner: podman") {
		t.Fatalf("imaj çekilince podman kalmalı:\n%s", out)
	}
}

func TestMigrateScriptDefaultsToBinaryWithoutRuntime(t *testing.T) {
	script := renderMigrateScript(t, map[string]string{"transmitter-linux-amd64": "00"})
	out, err := runChecks(t, script, stubDir(t, -1))
	if err != nil {
		t.Fatalf("checks başarısız olmamalı: %v\n%s", err, out)
	}
	if !strings.Contains(out, "RUNTIME=binary") || strings.Contains(out, "podman kurulsun") {
		t.Fatalf("çalışma zamanı yoksa soru sormadan binary kurmalı:\n%s", out)
	}
}

func TestMigrateScriptPullFailureWithoutBinaryStopsBeforeBundle(t *testing.T) {
	script := renderMigrateScript(t, nil)
	out, err := runChecks(t, script, stubDir(t, 1))
	if err == nil {
		t.Fatalf("binary yokken imaj çekilemezse kontroller durmalı:\n%s", out)
	}
	if !strings.Contains(out, "token henüz kullanılmadı") {
		t.Fatalf("hata token'ın yanmadığını söylemeli:\n%s", out)
	}
}

// As root in direct mode nothing ever calls pick_sudo, so SUDO must still be
// defined (empty) for start_binary to take the systemd branch instead of nohup.
func TestMigrateScriptRootDirectModeDefinesSudoForSystemd(t *testing.T) {
	var buf bytes.Buffer
	if err := installTmpl.ExecuteTemplate(&buf, "migrate.sh.tmpl", migrateData{
		OldURL: "https://old.example:443", Token: "tok", Mode: "direct", Target: "10.0.0.9", Port: 443,
		Image: "ghcr.io/x/transmitter:1", CurlFlags: "-fsSL", Version: "test", Sums: map[string]string{"transmitter-linux-amd64": "00"},
	}); err != nil {
		t.Fatal(err)
	}
	script := strings.Replace(buf.String(), "\nmain \"$@\"\n", "\n", 1)
	stub := stubDir(t, -1)
	if err := os.WriteFile(filepath.Join(stub, "id"), []byte("#!/bin/sh\necho 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "migrate.sh")
	// DIR is forced into the temp dir so the root branch does not touch /opt.
	body := strings.Replace(script, "DIR=/opt/transmitter;", "DIR='"+dir+"/opt';", 1)
	if err := os.WriteFile(path, []byte(body+"\nchecks\nprintf 'SUDO=%s\\n' \"${SUDO-UNSET}\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", path)
	cmd.Env = []string{"HOME=" + dir, "PATH=" + stub + ":/usr/bin:/bin:/usr/sbin:/sbin"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("checks başarısız olmamalı: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "SUDO=\n") {
		t.Fatalf("root iken SUDO boş ama tanımlı olmalı (systemd dalı için):\n%s", out)
	}
}
