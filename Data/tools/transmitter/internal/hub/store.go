package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// AgentRecord is a registered remote agent. Only token hashes are kept. After
// a reinstall the previous token stays valid until PrevTokenUntil or until the
// new token is first used, so the live agent is not stranded before the
// operator runs the new install command.
type AgentRecord struct {
	Name           string    `json:"name"`
	TokenHash      string    `json:"token_hash"`
	CreatedAt      time.Time `json:"created_at"`
	PrevTokenHash  string    `json:"prev_token_hash,omitempty"`
	PrevTokenUntil time.Time `json:"prev_token_until,omitempty"`
}

// tokenGrace is how long the previous token outlives a reinstall at most.
const tokenGrace = 15 * time.Minute

// State is everything the hub persists.
type State struct {
	Admin struct {
		PasswordHash string `json:"password_hash"`
	} `json:"admin"`
	Agents   []AgentRecord   `json:"agents"`
	Rules    []proto.Rule    `json:"rules"`
	HubAddrs []proto.HubAddr `json:"hub_addrs,omitempty"` // fallback addresses pushed to agents
	// Labels are panel-only display names keyed by agent name. The name itself
	// is the agent's identity (token, rules, its env file) and never changes.
	Labels map[string]string `json:"labels,omitempty"`
}

// Store is a mutex-guarded JSON file written atomically.
type Store struct {
	path string
	mu   sync.Mutex
	st   State
}

// OpenStore loads path if it exists, otherwise starts empty.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(b, &s.st); err != nil {
		return nil, fmt.Errorf("state dosyası bozuk (%s): %w", path, err)
	}
	return s, nil
}

// View runs fn with a read-only copy of the state.
func (s *Store) View(fn func(st *State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.st
	cp.Agents = append([]AgentRecord(nil), s.st.Agents...)
	cp.Rules = append([]proto.Rule(nil), s.st.Rules...)
	fn(&cp)
}

// Update runs fn on the live state and persists it if fn returns nil.
func (s *Store) Update(fn func(st *State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	backup := s.st
	backup.Agents = append([]AgentRecord(nil), s.st.Agents...)
	backup.Rules = append([]proto.Rule(nil), s.st.Rules...)
	if err := fn(&s.st); err != nil {
		s.st = backup
		return err
	}
	if err := s.save(); err != nil {
		s.st = backup
		return err
	}
	return nil
}

func (s *Store) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(&s.st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Rules returns a copy of the rule list.
func (s *Store) Rules() []proto.Rule {
	var out []proto.Rule
	s.View(func(st *State) { out = st.Rules })
	return out
}

// Rule returns the rule with id.
func (s *Store) Rule(id string) (proto.Rule, bool) {
	var r proto.Rule
	found := false
	s.View(func(st *State) {
		for _, x := range st.Rules {
			if x.ID == id {
				r, found = x, true
				return
			}
		}
	})
	return r, found
}
