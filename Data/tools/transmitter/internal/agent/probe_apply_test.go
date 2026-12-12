package agent

import (
	"testing"

	"github.com/drs0me1/transmitter/internal/proto"
)

func TestApplyProbed(t *testing.T) {
	probed := map[string]proto.Service{"22": {Kind: "ssh", Label: "OpenSSH 9.2", Probed: true}, "9999": {Kind: "db", Label: "Redis", Probed: true}}
	items := []proto.Service{{Addr: "0.0.0.0:22", Process: "sshd"}, {Addr: "127.0.0.1:80"}}
	out := applyProbed(items, probed)
	if out[0].Kind != "ssh" || out[0].Label != "OpenSSH 9.2" || !out[0].Probed || out[0].Process != "sshd" {
		t.Fatalf("22 numaralı port tanıma sonucunu almalı: %+v", out[0])
	}
	if out[1].Probed || out[1].Kind != "" {
		t.Fatalf("tanınmamış port değişmemeli: %+v", out[1])
	}
	if _, ok := probed["9999"]; ok {
		t.Fatal("artık dinlenmeyen portun kaydı silinmeli")
	}
}

func TestPortOf(t *testing.T) {
	for in, want := range map[string]string{"0.0.0.0:22": "22", "[::]:80": "80", "127.0.0.1:5432": "5432", "bozuk": ""} {
		if got := portOf(in); got != want {
			t.Fatalf("%s: %q, want %q", in, got, want)
		}
	}
}
