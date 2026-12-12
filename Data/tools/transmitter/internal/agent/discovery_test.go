package agent

import (
	"strings"
	"testing"
)

const procTCP = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 12345 1 0000000000000000 100 0 0 10 0
   1: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 22222 1 0000000000000000 100 0 0 10 0
   2: 0100007F:A3F2 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1000        0 33333 1 0000000000000000 20 4 30 10 -1
`

const procTCP6 = `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000000000000:1F90 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 44444 1 0000000000000000 100 0 0 10 0
   1: 00000000000000000000000001000000:170C 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 55555 1 0000000000000000 100 0 0 10 0
`

func TestParseProcNetTCP(t *testing.T) {
	svcs, inodes := parseProcNetTCP(strings.NewReader(procTCP), false)
	if len(svcs) != 2 {
		t.Fatalf("want 2 listeners, got %v", svcs)
	}
	if _, ok := svcs["127.0.0.1:8080"]; !ok {
		t.Errorf("missing 127.0.0.1:8080: %v", svcs)
	}
	if _, ok := svcs["0.0.0.0:22"]; !ok {
		t.Errorf("missing 0.0.0.0:22: %v", svcs)
	}
	if inodes["12345"] != "127.0.0.1:8080" {
		t.Errorf("inode map wrong: %v", inodes)
	}
	svcs6, _ := parseProcNetTCP(strings.NewReader(procTCP6), true)
	if _, ok := svcs6["[::]:8080"]; !ok {
		t.Errorf("missing [::]:8080: %v", svcs6)
	}
	if _, ok := svcs6["[::1]:5900"]; !ok {
		t.Errorf("missing [::1]:5900: %v", svcs6)
	}
}

const lsofOut = `COMMAND     PID        USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
rapportd    612 kullanici     8u  IPv4 0x1234      0t0  TCP *:49152 (LISTEN)
rapportd    612 kullanici     9u  IPv6 0x1235      0t0  TCP *:49152 (LISTEN)
ControlCe   640 kullanici    10u  IPv4 0x1236      0t0  TCP 127.0.0.1:7000 (LISTEN)
sshd        999        root    3u  IPv6 0x1237      0t0  TCP [::1]:2222 (LISTEN)
`

func TestParseLsof(t *testing.T) {
	svcs := parseLsof(strings.NewReader(lsofOut))
	if len(svcs) != 4 {
		t.Fatalf("want 4, got %+v", svcs)
	}
	if svcs[0].Addr != "[::1]:2222" || svcs[0].Process != "sshd" {
		t.Errorf("sorted by port, first should be 2222/sshd: %+v", svcs[0])
	}
	found := map[string]bool{}
	for _, s := range svcs {
		found[s.Addr] = true
	}
	for _, want := range []string{"0.0.0.0:49152", "[::]:49152", "[::1]:2222"} {
		if !found[want] {
			t.Errorf("missing %s in %+v", want, svcs)
		}
	}
}
