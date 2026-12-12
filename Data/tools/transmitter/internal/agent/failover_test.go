package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"

	"github.com/drs0me1/transmitter/internal/proto"
)

// fakeHub is the smallest hub an agent can talk to: TLS, the WebSocket
// endpoint, a yamux server, hello → rules (→ optional hub_addrs).
type fakeHub struct {
	srv    *httptest.Server
	url    string
	fp     string
	hellos chan proto.Msg
	acks   chan proto.Msg
	mu     sync.Mutex
	addrs  []proto.HubAddr
	sess   []*yamux.Session
}

func (h *fakeHub) push(addrs []proto.HubAddr) { h.mu.Lock(); h.addrs = addrs; h.mu.Unlock() }

// shutdown closes live sessions too: httptest cannot see hijacked WebSocket
// connections, but a real hub going away closes the socket.
func (h *fakeHub) shutdown() {
	h.mu.Lock()
	for _, s := range h.sess {
		s.Close()
	}
	h.mu.Unlock()
	h.srv.Close()
}

func newFakeHub(t *testing.T) *fakeHub {
	t.Helper()
	h := &fakeHub{hellos: make(chan proto.Msg, 16), acks: make(chan proto.Msg, 16)}
	h.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/connect" {
			http.NotFound(w, r)
			return
		}
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
		if err != nil {
			return
		}
		conn := websocket.NetConn(context.Background(), ws, websocket.MessageBinary)
		ycfg := yamux.DefaultConfig()
		ycfg.LogOutput = nil
		ycfg.Logger = log.New(io.Discard, "", 0)
		sess, err := yamux.Server(conn, ycfg)
		if err != nil {
			return
		}
		h.mu.Lock()
		h.sess = append(h.sess, sess)
		h.mu.Unlock()
		defer sess.Close()
		st, err := sess.AcceptStream()
		if err != nil {
			return
		}
		s := proto.NewStream(st)
		var hello proto.Msg
		if err := s.Recv(&hello); err != nil {
			return
		}
		h.hellos <- hello
		s.Send(proto.Msg{T: proto.TRules})
		h.mu.Lock()
		addrs := h.addrs
		h.mu.Unlock()
		if len(addrs) > 0 {
			s.Send(proto.Msg{T: proto.THubAddrs, HubAddrs: addrs})
		}
		for {
			var m proto.Msg
			if err := s.Recv(&m); err != nil {
				return
			}
			if m.T == proto.THubAddrsOK {
				h.acks <- m
			}
		}
	}))
	sum := sha256.Sum256(h.srv.Certificate().Raw)
	h.fp = "sha256:" + hex.EncodeToString(sum[:])
	h.url = "wss://" + strings.TrimPrefix(h.srv.URL, "https://")
	t.Cleanup(h.srv.Close)
	return h
}

func waitHello(t *testing.T, h *fakeHub, d time.Duration) proto.Msg {
	t.Helper()
	select {
	case m := <-h.hellos:
		return m
	case <-time.After(d):
		t.Fatalf("%s: %v içinde hello gelmedi", h.url, d)
		return proto.Msg{}
	}
}

func TestAgentSavesPushedAddrs(t *testing.T) {
	a, b := newFakeHub(t), newFakeHub(t)
	a.push([]proto.HubAddr{{URL: a.url, Fingerprint: a.fp}, {URL: b.url, Fingerprint: b.fp}})
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Run(ctx, Config{HubURL: a.url, Fingerprint: a.fp, Name: "w", Token: "t", StateDir: dir, DockerSock: "off", Logf: t.Logf})
	if m := waitHello(t, a, 5*time.Second); m.Via != a.url {
		t.Fatalf("hello via A olmalı: %+v", m)
	}
	select {
	case <-a.acks:
	case <-time.After(5 * time.Second):
		t.Fatal("hub_addrs_ok gelmedi")
	}
	st := loadHubState(dir)
	if st.Current != a.url || len(st.Addrs) != 2 || st.Addrs[1].URL != b.url {
		t.Fatalf("hubs.json: %+v", st)
	}
}

func TestFailoverPrefersLastGood(t *testing.T) {
	a, b := newFakeHub(t), newFakeHub(t)
	a.push([]proto.HubAddr{{URL: a.url, Fingerprint: a.fp}, {URL: b.url, Fingerprint: b.fp}})
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	go Run(ctx, Config{HubURL: a.url, Fingerprint: a.fp, Name: "w", Token: "t", StateDir: dir, DockerSock: "off", Logf: t.Logf})
	waitHello(t, a, 5*time.Second)
	<-a.acks
	a.shutdown() // primary gone: the agent must move to B without waiting a long backoff
	if m := waitHello(t, b, 10*time.Second); m.Via != b.url {
		t.Fatalf("B'ye geçmeli: %+v", m)
	}
	cancel()
	time.Sleep(200 * time.Millisecond)
	if st := loadHubState(dir); st.Current != b.url {
		t.Fatalf("current B olmalı: %+v", st)
	}
	// A fresh start with the saved state dials B first (A is still down).
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go Run(ctx2, Config{HubURL: a.url, Fingerprint: a.fp, Name: "w", Token: "t", StateDir: dir, DockerSock: "off", Logf: t.Logf})
	if m := waitHello(t, b, 3*time.Second); m.Via != b.url {
		t.Fatalf("yeniden başlayınca önce B denenmeli: %+v", m)
	}
	_ = os.Remove(filepath.Join(dir, hubStateFile))
}
