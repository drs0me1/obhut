package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// dockerSocket resolves the configured socket path: "off" disables, ""
// auto-detects the default socket, anything else is used as given.
func dockerSocket(cfg string) string {
	switch cfg {
	case "off", "0", "false":
		return ""
	case "":
		if _, err := os.Stat("/var/run/docker.sock"); err == nil {
			return "/var/run/docker.sock"
		}
		return ""
	}
	return cfg
}

// dockerContainer is the subset of the Engine API's /containers/json entry
// we care about.
type dockerContainer struct {
	Names []string `json:"Names"`
	Image string   `json:"Image"`
	State string   `json:"State"`
	Ports []struct {
		IP          string `json:"IP"`
		PrivatePort int    `json:"PrivatePort"`
		PublicPort  int    `json:"PublicPort"`
		Type        string `json:"Type"`
	} `json:"Ports"`
	NetworkSettings struct {
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// ListDockerServices asks the Docker (or Podman) API over a unix socket for
// running containers and returns their TCP ports: published ones on the host
// address, and exposed-but-unpublished ones on the container's own IP, which
// is reachable from the Docker host itself.
func ListDockerServices(ctx context.Context, sock string) ([]proto.Service, error) {
	// A new Transport per call: without DisableKeepAlives its idle connection
	// would stay open on docker.sock forever.
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/containers/json", nil)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return nil, fmt.Errorf("docker API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var list []dockerContainer
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&list); err != nil {
		return nil, fmt.Errorf("docker API yanıtı ayrıştırılamadı: %w", err)
	}
	return servicesFromContainers(list), nil
}

func servicesFromContainers(list []dockerContainer) []proto.Service {
	seen := map[string]proto.Service{}
	for _, c := range list {
		if c.State != "" && c.State != "running" {
			continue
		}
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		var ips []string
		for _, n := range c.NetworkSettings.Networks {
			if n.IPAddress != "" {
				ips = append(ips, n.IPAddress)
			}
		}
		sort.Strings(ips)
		for _, p := range c.Ports {
			if p.Type != "" && p.Type != "tcp" {
				continue
			}
			add := func(addr string) {
				if _, ok := seen[addr]; !ok {
					seen[addr] = proto.Service{Proto: "tcp", Addr: addr, Process: c.Image, Container: name}
				}
			}
			if p.PublicPort > 0 {
				host := p.IP
				if host == "" {
					host = "0.0.0.0"
				}
				add(net.JoinHostPort(host, strconv.Itoa(p.PublicPort)))
			}
			if p.PrivatePort > 0 {
				for _, ip := range ips {
					add(net.JoinHostPort(ip, strconv.Itoa(p.PrivatePort)))
				}
			}
		}
	}
	return sortServices(seen)
}

// mergeServices combines host and Docker discoveries; when both report the
// same address the Docker entry wins because it carries the container name.
func mergeServices(host, docker []proto.Service) []proto.Service {
	m := map[string]proto.Service{}
	for _, s := range host {
		m[s.Addr] = s
	}
	for _, s := range docker {
		if h, ok := m[s.Addr]; ok && s.Process == "" {
			s.Process = h.Process
		}
		m[s.Addr] = s
	}
	return sortServices(m)
}
