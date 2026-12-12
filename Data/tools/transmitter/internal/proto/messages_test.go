package proto

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
)

func TestMsgRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	in := Msg{T: TRules, Rules: []Rule{{ID: "r1", ListenAgent: "home", Listen: "127.0.0.1:2322", TargetAgent: "work", Target: "127.0.0.1:22", Enabled: true}}}
	if err := WriteMsg(&buf, in); err != nil {
		t.Fatal(err)
	}
	var out Msg
	if err := ReadMsg(bufio.NewReader(&buf), &out); err != nil {
		t.Fatal(err)
	}
	if out.V != Version || out.T != TRules || len(out.Rules) != 1 || out.Rules[0].Target != "127.0.0.1:22" {
		t.Fatalf("unexpected: %+v", out)
	}
}

func TestReadMsgRejectsWrongVersion(t *testing.T) {
	var m Msg
	err := ReadMsg(bufio.NewReader(strings.NewReader(`{"v":2,"t":"ping"}`+"\n")), &m)
	if err == nil {
		t.Fatal("expected error for version 2")
	}
}

func TestStreamHeaderThenRawBytes(t *testing.T) {
	// Bytes that arrive right after the header must survive the buffered read.
	a, b := net.Pipe()
	go func() {
		WriteMsg(a, Msg{T: TOK})
		a.Write([]byte("payload"))
		a.Close()
	}()
	s := NewStream(b)
	var m Msg
	if err := s.Recv(&m); err != nil || m.T != TOK {
		t.Fatalf("recv: %v %+v", err, m)
	}
	rest, _ := io.ReadAll(s)
	if string(rest) != "payload" {
		t.Fatalf("got %q", rest)
	}
}

func TestPipeCopiesBothWaysAndCloses(t *testing.T) {
	a1, a2 := net.Pipe()
	b1, b2 := net.Pipe()
	done := make(chan struct{})
	go func() { Pipe(a2, b1); close(done) }()
	go func() { a1.Write([]byte("hi")); a1.Close() }()
	got, _ := io.ReadAll(b2)
	if string(got) != "hi" {
		t.Fatalf("got %q", got)
	}
	<-done
}

func TestValidateHostPort(t *testing.T) {
	cases := map[string]bool{"127.0.0.1:22": true, ":8080": false, "host:0": false, "host:70000": false, "nocolon": false, "[::1]:443": true}
	for addr, ok := range cases {
		err := ValidateHostPort(addr, true)
		if (err == nil) != ok {
			t.Errorf("%q: err=%v want ok=%v", addr, err, ok)
		}
	}
	if err := ValidateHostPort(":8080", false); err != nil {
		t.Errorf("empty host allowed when not required: %v", err)
	}
}

func TestProbeMessagesRoundTrip(t *testing.T) {
	in := Msg{T: TProbe, Target: "127.0.0.1:22"}
	b, _ := json.Marshal(in)
	var out Msg
	if err := json.Unmarshal(b, &out); err != nil || out.T != "probe" || out.Target != "127.0.0.1:22" {
		t.Fatalf("probe: %s %v", b, err)
	}
	res := Msg{T: TProbeResult, Target: "127.0.0.1:22", Kind: "ssh", Detail: "OpenSSH 9.2"}
	b, _ = json.Marshal(res)
	if err := json.Unmarshal(b, &out); err != nil || out.T != "probe_result" || out.Kind != "ssh" || out.Detail != "OpenSSH 9.2" {
		t.Fatalf("probe_result: %s %v", b, err)
	}
	svc := Service{Addr: "127.0.0.1:22", Kind: "ssh", Label: "SSH", Probed: true}
	b, _ = json.Marshal(svc)
	var s2 Service
	if err := json.Unmarshal(b, &s2); err != nil || s2.Kind != "ssh" || s2.Label != "SSH" || !s2.Probed {
		t.Fatalf("service: %s %v", b, err)
	}
}

func TestHubAddrsRoundTrip(t *testing.T) {
	in := Msg{T: THubAddrs, HubAddrs: []HubAddr{{URL: "wss://tx.example.com:443"}, {URL: "wss://10.0.0.1:443", Fingerprint: "sha256:ab"}}, Msg: "migration"}
	b, _ := json.Marshal(in)
	var out Msg
	if err := json.Unmarshal(b, &out); err != nil || out.T != "hub_addrs" || len(out.HubAddrs) != 2 || out.HubAddrs[1].Fingerprint != "sha256:ab" {
		t.Fatalf("hub_addrs: %s %v", b, err)
	}
	hello := Msg{T: THello, Agent: "w", Via: "wss://tx.example.com:443"}
	b, _ = json.Marshal(hello)
	if err := json.Unmarshal(b, &out); err != nil || out.Via != "wss://tx.example.com:443" {
		t.Fatalf("via: %s %v", b, err)
	}
	if THubAddrsOK != "hub_addrs_ok" {
		t.Fatal("sabit adı")
	}
}

func TestStreamWindowFitsWSReadLimit(t *testing.T) {
	// yamux refuses windows below its 256 KiB default; a frame over the
	// WebSocket read limit would kill the whole agent link.
	if w, lim := int64(StreamWindow), int64(WSReadLimit); w < 256<<10 || w >= lim {
		t.Fatalf("StreamWindow=%d, 256 KiB ile WSReadLimit=%d arasında olmalı", w, lim)
	}
}
