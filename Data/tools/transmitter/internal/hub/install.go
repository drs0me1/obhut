package hub

import (
	"crypto/rand"
	"sync"
	"time"
)

// installEntry is a one-time install code bound to an agent and the plain
// token the install script must embed. Codes live in memory only: a hub
// restart invalidates them and the panel issues a new one.
type installEntry struct {
	Code    string
	Agent   string
	Token   string
	Expires time.Time
}

// installCodes holds at most one live code per agent.
type installCodes struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	byCode  map[string]installEntry
	byAgent map[string]string
}

func newInstallCodes(ttl time.Duration, now func() time.Time) *installCodes {
	return &installCodes{ttl: ttl, now: now, byCode: map[string]installEntry{}, byAgent: map[string]string{}}
}

const installCodeAlphabet = "abcdefghijklmnopqrstuvwxyz234567"

// newInstallCode returns 16 random base32 (lowercase) characters.
func newInstallCode() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = installCodeAlphabet[int(b[i])%len(installCodeAlphabet)]
	}
	return string(b)
}

// Issue creates a code for agent, replacing any earlier one.
func (c *installCodes) Issue(agent, token string) installEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.byAgent[agent]; ok {
		delete(c.byCode, old)
	}
	e := installEntry{Code: newInstallCode(), Agent: agent, Token: token, Expires: c.now().Add(c.ttl)}
	c.byCode[e.Code] = e
	c.byAgent[agent] = e.Code
	return e
}

// Lookup returns the live entry for code; expired codes are dropped.
func (c *installCodes) Lookup(code string) (installEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.byCode[code]
	if !ok {
		return installEntry{}, false
	}
	if !c.now().Before(e.Expires) {
		c.drop(e)
		return installEntry{}, false
	}
	return e, true
}

// Revoke removes the agent's code, if any (called when the agent connects).
func (c *installCodes) Revoke(agent string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if code, ok := c.byAgent[agent]; ok {
		c.drop(c.byCode[code])
	}
}

func (c *installCodes) drop(e installEntry) {
	delete(c.byCode, e.Code)
	if c.byAgent[e.Agent] == e.Code {
		delete(c.byAgent, e.Agent)
	}
}
