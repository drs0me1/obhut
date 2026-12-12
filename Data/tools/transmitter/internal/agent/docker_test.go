package agent

import (
	"encoding/json"
	"testing"

	"github.com/drs0me1/transmitter/internal/proto"
)

const containersJSON = `[
 {"Names":["/web"],"Image":"nginx:1.27","State":"running",
  "Ports":[{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"PrivatePort":443,"Type":"tcp"},{"PrivatePort":53,"Type":"udp"}],
  "NetworkSettings":{"Networks":{"bridge":{"IPAddress":"172.17.0.2"}}}},
 {"Names":["/db"],"Image":"postgres:16","State":"running",
  "Ports":[{"PrivatePort":5432,"Type":"tcp"}],
  "NetworkSettings":{"Networks":{"backend":{"IPAddress":"172.18.0.5"}}}},
 {"Names":["/old"],"Image":"busybox","State":"exited","Ports":[{"PrivatePort":9,"Type":"tcp"}],"NetworkSettings":{"Networks":{}}}
]`

func TestServicesFromContainers(t *testing.T) {
	var list []dockerContainer
	if err := json.Unmarshal([]byte(containersJSON), &list); err != nil {
		t.Fatal(err)
	}
	got := servicesFromContainers(list)
	want := map[string]string{"0.0.0.0:8080": "web", "172.17.0.2:80": "web", "172.17.0.2:443": "web", "172.18.0.5:5432": "db"}
	if len(got) != len(want) {
		t.Fatalf("want %d services, got %+v", len(want), got)
	}
	for _, s := range got {
		if want[s.Addr] != s.Container {
			t.Errorf("%s: container %q, want %q", s.Addr, s.Container, want[s.Addr])
		}
		if s.Process == "" {
			t.Errorf("%s: image missing", s.Addr)
		}
	}
}

func TestMergeServicesPrefersDockerEntry(t *testing.T) {
	host := []proto.Service{{Proto: "tcp", Addr: "0.0.0.0:8080", Process: "docker-proxy"}, {Proto: "tcp", Addr: "127.0.0.1:22", Process: "sshd"}}
	docker := []proto.Service{{Proto: "tcp", Addr: "0.0.0.0:8080", Process: "nginx:1.27", Container: "web"}}
	got := mergeServices(host, docker)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	for _, s := range got {
		if s.Addr == "0.0.0.0:8080" && (s.Container != "web" || s.Process != "nginx:1.27") {
			t.Errorf("docker entry should win: %+v", s)
		}
	}
	if dockerSocket("off") != "" || dockerSocket("/tmp/x.sock") != "/tmp/x.sock" {
		t.Error("dockerSocket resolution broken")
	}
}
