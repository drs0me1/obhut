package hub

import (
	"strings"
	"testing"

	"github.com/drs0me1/transmitter/internal/proto"
)

// The same port written two ways is the same port to the OS: localhost is
// 127.0.0.1, and a wildcard (0.0.0.0, ::) takes the port on every address.
// The hub must reject such a rule when it is saved, not leave the agent to
// fail with "address already in use".
func TestListenConflictVariants(t *testing.T) {
	cases := []struct {
		existing, add string
		conflict      bool
	}{
		{"127.0.0.1:2222", "127.0.0.1:2222", true},
		{"127.0.0.1:2222", "localhost:2222", true},
		{"127.0.0.1:2222", "LOCALHOST:2222", true},
		{"localhost:2222", "127.0.0.1:2222", true},
		{"127.0.0.1:2222", "0.0.0.0:2222", true},
		{"0.0.0.0:2222", "127.0.0.1:2222", true},
		{"0.0.0.0:2222", "192.168.1.5:2222", true},
		{"[::]:2222", "127.0.0.1:2222", true},
		{"127.0.0.1:2222", "[::]:2222", true},
		{"127.0.0.1:2222", "0.0.0.0:2223", false},
		{"127.0.0.1:2222", "192.168.1.5:2222", false},
		{"127.0.0.1:2222", "[::1]:2222", false},
	}
	for _, c := range cases {
		st := &State{Agents: []AgentRecord{{Name: "work"}, {Name: "home"}}, Rules: []proto.Rule{{ID: "r1", Name: "Pardus SSH", ListenAgent: "home", Listen: c.existing}}}
		r := proto.Rule{ListenAgent: "home", Listen: c.add, TargetAgent: "work", Target: "127.0.0.1:22"}
		err := normalizeRule(st, nil, &r)
		if c.conflict && err == nil {
			t.Errorf("%s varken %s kabul edildi; çakışma bekleniyordu", c.existing, c.add)
		}
		if !c.conflict && err != nil {
			t.Errorf("%s varken %s reddedildi: %v", c.existing, c.add, err)
		}
		if c.conflict && err != nil && !strings.Contains(err.Error(), c.existing) {
			t.Errorf("hata mevcut kuralın adresini göstermeli (%s): %v", c.existing, err)
		}
	}
}

// A rule may change its own address, and another agent may use the same port.
func TestListenConflictSelfAndOtherAgent(t *testing.T) {
	st := &State{Agents: []AgentRecord{{Name: "work"}, {Name: "home"}}, Rules: []proto.Rule{{ID: "r1", ListenAgent: "home", Listen: "127.0.0.1:2222"}}}
	self := proto.Rule{ID: "r1", ListenAgent: "home", Listen: "0.0.0.0:2222", TargetAgent: "work", Target: "127.0.0.1:22"}
	if err := normalizeRule(st, nil, &self); err != nil {
		t.Fatalf("kural kendi adresini değiştirebilmeli: %v", err)
	}
	other := proto.Rule{ListenAgent: "work", Listen: "0.0.0.0:2222", TargetAgent: "home", Target: "127.0.0.1:22"}
	if err := normalizeRule(st, nil, &other); err != nil {
		t.Fatalf("başka ajanda aynı port serbest olmalı: %v", err)
	}
}
