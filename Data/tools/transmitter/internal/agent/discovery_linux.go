package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/drs0me1/transmitter/internal/proto"
)

// ListListening reads /proc/net/tcp{,6} and, best effort, maps sockets to
// process names through /proc/<pid>/fd. Requires host network (and pid)
// namespaces to see the host's services from a container.
func ListListening(ctx context.Context) ([]proto.Service, error) {
	all := map[string]proto.Service{}
	inodes := map[string]string{}
	for _, p := range []struct {
		path string
		v6   bool
	}{{"/proc/net/tcp", false}, {"/proc/net/tcp6", true}} {
		f, err := os.Open(p.path)
		if err != nil {
			continue
		}
		svcs, ins := parseProcNetTCP(f, p.v6)
		f.Close()
		for k, v := range svcs {
			all[k] = v
		}
		for k, v := range ins {
			inodes[k] = v
		}
	}
	if len(inodes) > 0 {
		for inode, comm := range socketOwners(inodes) {
			if addr, ok := inodes[inode]; ok {
				s := all[addr]
				s.Process = comm
				all[addr] = s
			}
		}
	}
	return sortServices(all), nil
}

// socketOwners scans /proc/*/fd for "socket:[inode]" links. Unreadable
// processes (other users, without CAP_SYS_PTRACE) are skipped silently.
func socketOwners(want map[string]string) map[string]string {
	out := map[string]string{}
	pids, _ := filepath.Glob("/proc/[0-9]*")
	for _, pdir := range pids {
		fds, err := os.ReadDir(pdir + "/fd")
		if err != nil {
			continue
		}
		var comm string
		for _, fd := range fds {
			link, err := os.Readlink(pdir + "/fd/" + fd.Name())
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")
			if _, ok := want[inode]; !ok {
				continue
			}
			if comm == "" {
				b, _ := os.ReadFile(pdir + "/comm")
				comm = strings.TrimSpace(string(b))
			}
			out[inode] = comm
		}
	}
	return out
}
