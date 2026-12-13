package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

func TestHubStateSaveLoad(t *testing.T) {
	dir := t.TempDir()
	st := hubState{Current: "wss://b.example.com:443", Addrs: []proto.HubAddr{{URL: "wss://a.example.com:443"}, {URL: "wss://10.0.0.1:443", Fingerprint: "sha256:ab"}}, ReceivedAt: time.Now()}
	if err := st.save(dir); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(filepath.Join(dir, "hubs.json"))
	if fi == nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("hubs.json 0600 olmalı: %v", fi)
	}
	got := loadHubState(dir)
	if got.Current != st.Current || len(got.Addrs) != 2 || got.Addrs[1].Fingerprint != "sha256:ab" {
		t.Fatalf("yükleme: %+v", got)
	}
	if empty := loadHubState(t.TempDir()); empty.Current != "" || len(empty.Addrs) != 0 {
		t.Fatalf("dosya yokken boş olmalı: %+v", empty)
	}
}

func TestHubStateUnwritableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root her yere yazar")
	}
	dir := filepath.Join(t.TempDir(), "ro")
	os.MkdirAll(dir, 0o500)
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	if err := (hubState{Current: "x"}).save(dir); err == nil {
		t.Fatal("yazılamayan dizinde hata bekleniyordu")
	}
	if st := loadHubState(dir); st.Current != "" {
		t.Fatalf("okunamayınca boş olmalı: %+v", st)
	}
}

func TestCandidatesOrder(t *testing.T) {
	cfg := Config{HubURL: "wss://tx.example.com:443", Fingerprint: "sha256:env"}
	st := hubState{Current: "wss://10.0.0.1:443", Addrs: []proto.HubAddr{{URL: "wss://tx.example.com:443"}, {URL: "wss://10.0.0.1:443", Fingerprint: "sha256:ip"}, {URL: "wss://10.0.0.2:443", Fingerprint: "sha256:ip2"}}}
	got := candidateAddrs(cfg, st)
	want := []string{"wss://10.0.0.1:443", "wss://tx.example.com:443", "wss://10.0.0.2:443"}
	if len(got) != len(want) {
		t.Fatalf("aday sayısı: %+v", got)
	}
	for i := range want {
		if got[i].URL != want[i] {
			t.Fatalf("sıra: %+v", got)
		}
	}
	if got[0].Fingerprint != "sha256:ip" || got[1].Fingerprint != "sha256:env" {
		t.Fatalf("parmak izleri: %+v", got)
	}
	// no state: env only
	if got := candidateAddrs(cfg, hubState{}); len(got) != 1 || got[0].URL != cfg.HubURL {
		t.Fatalf("yalnız env: %+v", got)
	}
}

func TestCandidatesSkipInvalid(t *testing.T) {
	cfg := Config{HubURL: "wss://tx.example.com:443"}
	st := hubState{Addrs: []proto.HubAddr{{URL: "ws://10.0.0.1:443", Fingerprint: "sha256:x"}, {URL: "wss://10.0.0.1:443"}, {URL: "wss://[fd00::1]:443"}, {URL: "wss://other.example.com:443"}}}
	got := candidateAddrs(cfg, st)
	if len(got) != 2 || got[0].URL != cfg.HubURL || got[1].URL != "wss://other.example.com:443" {
		t.Fatalf("ws:// ve parmak izsiz IP atlanmalı: %+v", got)
	}
	if !isIPHost("wss://10.0.0.1:443") || !isIPHost("wss://[fd00::1]:443") || isIPHost("wss://tx.example.com:443") {
		t.Fatal("isIPHost")
	}
}

func TestDefaultStateDir(t *testing.T) {
	d := DefaultStateDir()
	switch runtime.GOOS {
	case "darwin":
		if !strings.HasSuffix(d, "Library/Application Support/Transmitter/state") {
			t.Fatal(d)
		}
	case "linux":
		if os.Geteuid() == 0 && d != "/var/lib/transmitter-agent" || os.Geteuid() != 0 && !strings.HasSuffix(d, ".local/state/transmitter") {
			t.Fatal(d)
		}
	case "windows":
		if !strings.HasSuffix(d, `Transmitter\state`) {
			t.Fatal(d)
		}
	}
}

// Review finding: after a migration the agent lives on a pushed address;
// clearing the list on the new hub must not strand it on the dead env URL.
func TestCandidatesKeepsCurrentAfterListCleared(t *testing.T) {
	cfg := Config{HubURL: "wss://old.example.com:443"}
	st := hubState{Current: "wss://10.0.0.2:443", CurrentFP: "sha256:cur", Addrs: nil}
	got := candidateAddrs(cfg, st)
	if len(got) != 2 || got[0].URL != "wss://10.0.0.2:443" || got[0].Fingerprint != "sha256:cur" || got[1].URL != cfg.HubURL {
		t.Fatalf("current listeden düşse de parmak iziyle aday kalmalı: %+v", got)
	}
}

// DD-305: the hub's list carries the name and the server's IP. An expired name leaves the IP to dial; after the
// server moves, the agent comes in by the name, and the new list puts the new IP in the old one's place.
func TestCandidatesFollowTheServersIP(t *testing.T) {
	cfg := Config{HubURL: "wss://tx.example.com:443", Fingerprint: "sha256:hub"}
	name := proto.HubAddr{URL: "wss://tx.example.com:443", Fingerprint: "sha256:hub"}
	oldIP := proto.HubAddr{URL: "wss://203.0.113.7:443", Fingerprint: "sha256:hub"}
	newIP := proto.HubAddr{URL: "wss://198.51.100.9:443", Fingerprint: "sha256:hub"}
	urls := func(st hubState) string {
		var out []string
		for _, a := range candidateAddrs(cfg, st) {
			out = append(out, a.URL)
		}
		return strings.Join(out, " ")
	}
	// The name has expired: the old IP is still in the list (and the last that worked).
	if got := urls(hubState{Current: oldIP.URL, CurrentFP: "sha256:hub", Addrs: []proto.HubAddr{name, oldIP}}); got != oldIP.URL+" "+name.URL {
		t.Fatalf("ad düştüğünde: %s", got)
	}
	// Moved: the old IP fails, the name connects and the hub's new list replaces the old one.
	got := urls(hubState{Current: name.URL, Addrs: []proto.HubAddr{name, newIP}})
	if got != name.URL+" "+newIP.URL || strings.Contains(got, oldIP.URL) {
		t.Fatalf("taşındıktan sonra: %s", got)
	}
}
