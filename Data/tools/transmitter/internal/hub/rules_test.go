package hub

import (
	"testing"

	"github.com/drs0me1/transmitter/internal/proto"
)

func TestNormalizeRule(t *testing.T) {
	st := &State{Agents: []AgentRecord{{Name: "work"}, {Name: "home"}}, Rules: []proto.Rule{{ID: "r1", ListenAgent: "home", Listen: "127.0.0.1:2322"}}}
	ok := proto.Rule{ListenAgent: "home", Listen: ":18080", TargetAgent: "work", Target: "127.0.0.1:80"}
	if err := normalizeRule(st, nil, &ok); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}
	if ok.Listen != "127.0.0.1:18080" {
		t.Fatalf("empty host should default to loopback, got %q", ok.Listen)
	}
	bad := []proto.Rule{
		{ListenAgent: "nope", Listen: ":1", TargetAgent: "work", Target: "h:1"},
		{ListenAgent: "home", Listen: ":1", TargetAgent: "ghost", Target: "h:1"},
		{ListenAgent: "home", Listen: "x", TargetAgent: "work", Target: "h:1"},
		{ListenAgent: "home", Listen: ":1", TargetAgent: "work", Target: ":80"},
		{ListenAgent: "home", Listen: "127.0.0.1:2322", TargetAgent: "work", Target: "h:1"}, // duplicate listen
	}
	for i, r := range bad {
		if err := normalizeRule(st, nil, &r); err == nil {
			t.Errorf("case %d accepted: %+v", i, r)
		}
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, 1e9)
	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("first two must pass")
	}
	if l.Allow("a") {
		t.Fatal("third must be blocked")
	}
	if !l.Allow("b") {
		t.Fatal("other key unaffected")
	}
}

func TestTokenHashing(t *testing.T) {
	tok := NewToken()
	if !TokenMatches(tok, HashToken(tok)) || TokenMatches(tok+"x", HashToken(tok)) {
		t.Fatal("token match broken")
	}
	if !ValidAgentName("work-1") || ValidAgentName("Work") || ValidAgentName("") {
		t.Fatal("name validation broken")
	}
}
