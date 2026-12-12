package agent

import (
	"strings"
	"testing"
)

// English Windows: `netstat -ano -p tcp` / `-p tcpv6`, plus one line as a
// German Windows prints it (state word localized) — the parser must not
// depend on "LISTENING".
const netstatOut = "\r\n" +
	"Active Connections\r\n" +
	"\r\n" +
	"  Proto  Local Address          Foreign Address        State           PID\r\n" +
	"  TCP    0.0.0.0:135            0.0.0.0:0              LISTENING       1016\r\n" +
	"  TCP    0.0.0.0:49664          0.0.0.0:0              LISTENING       4\r\n" +
	"  TCP    127.0.0.1:5432         0.0.0.0:0              LISTENING       2044\r\n" +
	"  TCP    192.168.1.20:50112     52.1.2.3:443           ESTABLISHED     7788\r\n" +
	"  TCP    0.0.0.0:3389           0.0.0.0:0              ABHÖREN         900\r\n" +
	"  TCP    [::]:135               [::]:0                 LISTENING       1016\r\n" +
	"  TCP    [::1]:49700            [::1]:5432             TIME_WAIT       0\r\n"

const tasklistOut = "\"System\",\"4\",\"Services\",\"0\",\"148 K\"\r\n" +
	"\"svchost.exe\",\"1016\",\"Services\",\"0\",\"12.340 K\"\r\n" +
	"\"postgres.exe\",\"2044\",\"Services\",\"0\",\"45.000 K\"\r\n"

func TestParseNetstat(t *testing.T) {
	l := parseNetstat(strings.NewReader(netstatOut))
	want := map[string]string{"0.0.0.0:135": "1016", "0.0.0.0:49664": "4", "127.0.0.1:5432": "2044", "0.0.0.0:3389": "900", "[::]:135": "1016"}
	if len(l) != len(want) {
		t.Fatalf("%d dinleyici bekleniyordu, %d var: %v", len(want), len(l), l)
	}
	for addr, pid := range want {
		if l[addr] != pid {
			t.Errorf("%s → %q, beklenen %q", addr, l[addr], pid)
		}
	}
}

func TestParseTasklist(t *testing.T) {
	m := parseTasklist(strings.NewReader(tasklistOut))
	if m["1016"] != "svchost.exe" || m["2044"] != "postgres.exe" || m["4"] != "System" || len(m) != 3 {
		t.Fatalf("tasklist: %v", m)
	}
}

func TestNetstatServices(t *testing.T) {
	svcs := netstatServices(parseNetstat(strings.NewReader(netstatOut)), parseTasklist(strings.NewReader(tasklistOut)))
	if len(svcs) != 5 {
		t.Fatalf("5 servis bekleniyordu: %+v", svcs)
	}
	if svcs[0].Addr != "0.0.0.0:135" || svcs[0].Process != "svchost.exe" || svcs[0].Proto != "tcp" {
		t.Errorf("ilk satır 135/svchost olmalı: %+v", svcs[0])
	}
	if svcs[1].Addr != "[::]:135" || svcs[1].Process != "svchost.exe" {
		t.Errorf("ikinci satır [::]:135/svchost olmalı: %+v", svcs[1])
	}
	byAddr := map[string]string{}
	for _, s := range svcs {
		byAddr[s.Addr] = s.Process
	}
	if byAddr["127.0.0.1:5432"] != "postgres.exe" || byAddr["0.0.0.0:49664"] != "System" {
		t.Errorf("süreç eşlemesi: %v", byAddr)
	}
	if p, ok := byAddr["0.0.0.0:3389"]; !ok || p != "" {
		t.Errorf("tasklist'te olmayan PID için ad boş kalmalı, satır düşmemeli: %v", byAddr)
	}
}
