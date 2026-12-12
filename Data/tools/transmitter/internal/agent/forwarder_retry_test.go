package agent

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// recorder captures control messages the forwarder sends to the hub.
type recorder struct {
	mu   sync.Mutex
	msgs []proto.Msg
}

func (r *recorder) send(m proto.Msg) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, m)
	return nil
}

func (r *recorder) errorsFor(rule string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, m := range r.msgs {
		if m.T == proto.TRuleError && m.Rule == rule {
			out = append(out, m.Msg)
		}
	}
	return out
}

func freeAddr(t *testing.T) (string, net.Listener) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln.Addr().String(), ln
}

// A rule whose port is busy when the rules arrive is retried; once the port
// frees up the listener opens and the hub is told the error is gone.
func TestForwarderRetriesWhenPortFrees(t *testing.T) {
	addr, occupier := freeAddr(t)
	rec := &recorder{}
	f := newForwarderWith("home", t.Logf, rec.send)
	defer f.closeAll()
	rule := proto.Rule{ID: "r1", ListenAgent: "home", Listen: addr, TargetAgent: "hub", Target: "127.0.0.1:8444", Enabled: true}
	f.reconcile([]proto.Rule{rule})
	if f.listening("r1") {
		t.Fatal("port doluyken dinlemeye başlamamalı")
	}
	if errs := rec.errorsFor("r1"); len(errs) != 1 || errs[0] == "" {
		t.Fatalf("ilk hata hub'a gitmeli: %q", errs)
	}
	// Still busy: a retry must not spam the same error again.
	f.retry()
	if errs := rec.errorsFor("r1"); len(errs) != 1 {
		t.Fatalf("aynı hata tekrar gönderilmemeli: %q", errs)
	}
	occupier.Close()
	f.retry()
	if !f.listening("r1") {
		t.Fatal("port boşalınca yeniden deneme dinleyiciyi açmalı")
	}
	if errs := rec.errorsFor("r1"); len(errs) != 2 || errs[1] != "" {
		t.Fatalf("başarı hub'a boş hata olarak bildirilmeli: %q", errs)
	}
}

// A rule removed (or disabled) while pending is forgotten: retry does not
// resurrect it.
func TestForwarderRetryForgetsRemovedRule(t *testing.T) {
	addr, occupier := freeAddr(t)
	rec := &recorder{}
	f := newForwarderWith("home", t.Logf, rec.send)
	defer f.closeAll()
	f.reconcile([]proto.Rule{{ID: "r1", ListenAgent: "home", Listen: addr, Enabled: true}})
	f.reconcile(nil)
	occupier.Close()
	f.retry()
	if f.listening("r1") {
		t.Fatal("kaldırılan kural yeniden denenmemeli")
	}
}

// retryLoop drives retry on a ticker until the context ends.
func TestForwarderRetryLoopOpensListener(t *testing.T) {
	addr, occupier := freeAddr(t)
	rec := &recorder{}
	f := newForwarderWith("home", t.Logf, rec.send)
	defer f.closeAll()
	f.reconcile([]proto.Rule{{ID: "r1", ListenAgent: "home", Listen: addr, Enabled: true}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.retryLoop(ctx, 20*time.Millisecond)
	occupier.Close()
	deadline := time.Now().Add(3 * time.Second)
	for !f.listening("r1") {
		if time.Now().After(deadline) {
			t.Fatal("retryLoop 3 sn içinde dinleyiciyi açmadı")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
