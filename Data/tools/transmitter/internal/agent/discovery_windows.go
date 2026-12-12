package agent

import (
	"bytes"
	"context"
	"os/exec"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// ListListening shells out to netstat (IPv4 and IPv6 separately) and maps
// PIDs to image names through tasklist; both ship with every Windows.
// A tasklist failure only loses the names, never the listeners.
func ListListening(ctx context.Context) ([]proto.Service, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	listeners := map[string]string{}
	for _, family := range []string{"tcp", "tcpv6"} {
		out, err := exec.CommandContext(cctx, "netstat", "-ano", "-p", family).Output()
		if err != nil && len(out) == 0 {
			return nil, err
		}
		for addr, pid := range parseNetstat(bytes.NewReader(out)) {
			listeners[addr] = pid
		}
	}
	tasks := map[string]string{}
	if out, err := exec.CommandContext(cctx, "tasklist", "/fo", "csv", "/nh").Output(); err == nil {
		tasks = parseTasklist(bytes.NewReader(out))
	}
	return netstatServices(listeners, tasks), nil
}
