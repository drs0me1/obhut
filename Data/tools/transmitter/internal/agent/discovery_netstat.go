package agent

import (
	"bufio"
	"encoding/csv"
	"io"
	"net"
	"strings"

	"github.com/drs0me1/transmitter/internal/proto"
)

// parseNetstat parses Windows `netstat -ano -p tcp` (or tcpv6) output and
// returns local address → PID for listening sockets. A listener is any TCP
// row whose foreign address has port 0: the state column ("LISTENING",
// "ABHÖREN", …) is localized and therefore not consulted.
func parseNetstat(r io.Reader) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 5 || !strings.EqualFold(f[0], "TCP") {
			continue
		}
		if _, port, err := net.SplitHostPort(f[2]); err != nil || port != "0" {
			continue
		}
		if _, _, err := net.SplitHostPort(f[1]); err != nil {
			continue
		}
		out[f[1]] = f[4]
	}
	return out
}

// parseTasklist parses `tasklist /fo csv /nh` and returns PID → image name.
func parseTasklist(r io.Reader) map[string]string {
	out := map[string]string{}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	for {
		rec, err := cr.Read()
		if err != nil {
			return out
		}
		if len(rec) >= 2 && rec[1] != "" {
			out[rec[1]] = rec[0]
		}
	}
}

// netstatServices joins listeners with process names; a PID tasklist does
// not know keeps the listener with an empty name.
func netstatServices(listeners, tasks map[string]string) []proto.Service {
	m := make(map[string]proto.Service, len(listeners))
	for addr, pid := range listeners {
		m[addr] = proto.Service{Proto: "tcp", Addr: addr, Process: tasks[pid]}
	}
	return sortServices(m)
}
