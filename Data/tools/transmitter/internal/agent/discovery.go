package agent

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/drs0me1/transmitter/internal/proto"
)

// parseProcNetTCP parses /proc/net/tcp or /proc/net/tcp6 and returns the
// LISTEN sockets with the inode that owns each (for process lookup).
func parseProcNetTCP(r io.Reader, v6 bool) (map[string]proto.Service, map[string]string) {
	services := map[string]proto.Service{}
	inodes := map[string]string{} // inode -> addr
	sc := bufio.NewScanner(r)
	sc.Scan() // header
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 10 || f[3] != "0A" {
			continue
		}
		addr, err := decodeProcAddr(f[1], v6)
		if err != nil {
			continue
		}
		services[addr] = proto.Service{Proto: "tcp", Addr: addr}
		inodes[f[9]] = addr
	}
	return services, inodes
}

// decodeProcAddr turns "0100007F:1F90" into "127.0.0.1:8080". IPv4 and each
// 32-bit word of IPv6 are stored little-endian by the kernel.
func decodeProcAddr(s string, v6 bool) (string, error) {
	hexIP, hexPort, ok := strings.Cut(s, ":")
	if !ok {
		return "", fmt.Errorf("bad addr %q", s)
	}
	b, err := hex.DecodeString(hexIP)
	if err != nil {
		return "", err
	}
	port, err := strconv.ParseUint(hexPort, 16, 16)
	if err != nil {
		return "", err
	}
	var ip net.IP
	switch {
	case !v6 && len(b) == 4:
		ip = net.IPv4(b[3], b[2], b[1], b[0])
	case v6 && len(b) == 16:
		ip = make(net.IP, 16)
		for w := 0; w < 4; w++ {
			ip[w*4+0], ip[w*4+1], ip[w*4+2], ip[w*4+3] = b[w*4+3], b[w*4+2], b[w*4+1], b[w*4+0]
		}
		if v4 := ip.To4(); v4 != nil && !ip.Equal(net.IPv6zero) {
			ip = v4
		}
	default:
		return "", fmt.Errorf("bad ip length %d", len(b))
	}
	return net.JoinHostPort(ip.String(), strconv.FormatUint(port, 10)), nil
}

// parseLsof parses `lsof -nP -iTCP -sTCP:LISTEN` output (macOS/BSD).
func parseLsof(r io.Reader) []proto.Service {
	seen := map[string]proto.Service{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 10 || f[0] == "COMMAND" || f[len(f)-1] != "(LISTEN)" {
			continue
		}
		name := f[len(f)-2]
		typ := f[4]
		host, port, err := net.SplitHostPort(name)
		if err != nil {
			continue
		}
		if host == "*" {
			if typ == "IPv6" {
				host = "::"
			} else {
				host = "0.0.0.0"
			}
		}
		addr := net.JoinHostPort(host, port)
		if _, ok := seen[addr]; !ok {
			seen[addr] = proto.Service{Proto: "tcp", Addr: addr, Process: f[0]}
		}
	}
	return sortServices(seen)
}

func sortServices(m map[string]proto.Service) []proto.Service {
	out := make([]proto.Service, 0, len(m))
	for _, s := range m {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		_, pi, _ := net.SplitHostPort(out[i].Addr)
		_, pj, _ := net.SplitHostPort(out[j].Addr)
		a, _ := strconv.Atoi(pi)
		b, _ := strconv.Atoi(pj)
		if a != b {
			return a < b
		}
		return out[i].Addr < out[j].Addr
	})
	return out
}
