package agent

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// hubState is what the agent remembers about how to reach the hub beyond
// its own configuration: the fallback list the hub pushed and the address
// that worked last. Stored as hubs.json in Config.StateDir.
type hubState struct {
	Current    string          `json:"current"`
	CurrentFP  string          `json:"current_fingerprint,omitempty"` // pin of Current, kept even if the list is cleared
	Addrs      []proto.HubAddr `json:"addrs"`
	ReceivedAt time.Time       `json:"received_at"`
}

const hubStateFile = "hubs.json"

// loadHubState returns an empty state when the file is missing or unreadable.
func loadHubState(dir string) hubState {
	if dir == "" {
		return hubState{}
	}
	b, err := os.ReadFile(filepath.Join(dir, hubStateFile))
	if err != nil {
		return hubState{}
	}
	var st hubState
	if json.Unmarshal(b, &st) != nil {
		return hubState{}
	}
	return st
}

// save writes hubs.json atomically with mode 0600.
func (s hubState) save(dir string) error {
	if dir == "" {
		return errors.New("durum dizini ayarlı değil")
	}
	_ = os.MkdirAll(dir, 0o700)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, hubStateFile)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// isIPHost reports whether the URL's host is a literal IP address.
func isIPHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return net.ParseIP(u.Hostname()) != nil
}

// validPushedAddr accepts only wss:// and requires a fingerprint for IPs
// (there is no CA to vouch for a bare address).
func validPushedAddr(a proto.HubAddr) bool {
	return strings.HasPrefix(a.URL, "wss://") && (!isIPHost(a.URL) || a.Fingerprint != "")
}

// candidateAddrs is the dial order: the last address that worked, then the
// configured one, then the rest of the pushed list. The configured address
// is always included; pushed entries must pass validPushedAddr.
func candidateAddrs(cfg Config, st hubState) []proto.HubAddr {
	env := proto.HubAddr{URL: cfg.HubURL, Fingerprint: cfg.Fingerprint}
	var out []proto.HubAddr
	seen := map[string]bool{}
	add := func(a proto.HubAddr, force bool) {
		if a.URL == "" || seen[a.URL] || (!force && !validPushedAddr(a)) {
			return
		}
		seen[a.URL] = true
		out = append(out, a)
	}
	if st.Current != "" {
		if st.Current == env.URL {
			add(env, true)
		} else {
			found := false
			for _, a := range st.Addrs {
				if a.URL == st.Current {
					add(a, false)
					found = true
					break
				}
			}
			// After a migration the agent lives on a pushed address; a cleared
			// list must not strand it on the (dead) configured URL.
			if !found {
				add(proto.HubAddr{URL: st.Current, Fingerprint: st.CurrentFP}, false)
			}
		}
	}
	add(env, true)
	for _, a := range st.Addrs {
		add(a, false)
	}
	return out
}

// DefaultStateDir is where hubs.json lives when TRANSMITTER_STATE_DIR is unset.
func DefaultStateDir() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Transmitter", "state")
	case "windows":
		pd := os.Getenv("ProgramData")
		if pd == "" {
			pd = `C:\ProgramData`
		}
		return filepath.Join(pd, "Transmitter", "state")
	default:
		if os.Geteuid() == 0 {
			return "/var/lib/transmitter-agent"
		}
		if x := os.Getenv("XDG_STATE_HOME"); x != "" {
			return filepath.Join(x, "transmitter")
		}
		return filepath.Join(home, ".local", "state", "transmitter")
	}
}
