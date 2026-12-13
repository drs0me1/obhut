// Command transmitter runs either the hub (Obhut's tunnel hub, DD-299) or an agent.
//
//	transmitter hub      # reads TRANSMITTER_* for the hub
//	transmitter agent [--env dosya]   # reads TRANSMITTER_* for an agent (optionally from a file)
//	transmitter version
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/drs0me1/transmitter/internal/agent"
	"github.com/drs0me1/transmitter/internal/buildinfo"
	"github.com/drs0me1/transmitter/internal/hub"
)

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "hub":
		err = runHub(ctx)
	case "agent":
		// Started by the Windows service manager: the SCM, not SIGINT/SIGTERM,
		// owns the lifetime, and output goes to a log file next to agent.env.
		logPath := filepath.Join(os.Getenv("ProgramData"), "Transmitter", "agent.log")
		var handled bool
		handled, err = agent.RunAsService("transmitter-agent", logPath, func(c context.Context) error { return runAgent(c, os.Args[2:]) })
		if !handled {
			err = runAgent(ctx, os.Args[2:])
		}
	case "version":
		fmt.Println("transmitter", buildinfo.Version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil && ctx.Err() == nil {
		log.Fatalf("hata: %v", err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "kullanım: transmitter hub | agent [--env dosya] | version  (yapılandırma TRANSMITTER_* ortam değişkenleriyle)")
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func runHub(ctx context.Context) error {
	h, err := hub.New(hub.Config{
		Listen:        os.Getenv("TRANSMITTER_LISTEN"),
		ManageSocket:  os.Getenv("TRANSMITTER_MANAGE_SOCKET"),
		DataDir:       env("TRANSMITTER_DATA_DIR", "data"),
		PublicURL:     publicURL(os.Getenv("TRANSMITTER_PUBLIC_URL"), os.Getenv("GENEL_AD")),
		ServerTargets: strings.Fields(os.Getenv("TRANSMITTER_SERVER_TARGETS")),
		DistDir:       env("TRANSMITTER_DIST_DIR", "dist"),
	})
	if err != nil {
		return err
	}
	return h.Run(ctx)
}

// publicURL puts Obhut's public name (GENEL_AD in config.env, the unit's EnvironmentFile, DD-305) in
// place of the address's host and keeps its port; without a name the address stays as given.
func publicURL(addr, name string) string {
	u, err := url.Parse(addr)
	if name == "" || err != nil || u.Port() == "" {
		return addr
	}
	u.Host = net.JoinHostPort(name, u.Port())
	return u.String()
}

// runAgent parses the agent flags: --env loads TRANSMITTER_* from a file
// first (Windows services have no practical way to receive an environment).
func runAgent(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("agent", flag.ContinueOnError)
	envFile := fs.String("env", "", "ortam değişkenlerini bu dosyadan oku (KEY=DEĞER satırları)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *envFile != "" {
		if err := agent.ApplyEnvFile(*envFile); err != nil {
			return err
		}
	}
	return agent.Run(ctx, agent.Config{
		HubURL:      os.Getenv("TRANSMITTER_HUB_URL"),
		Name:        os.Getenv("TRANSMITTER_AGENT_NAME"),
		Token:       os.Getenv("TRANSMITTER_TOKEN"),
		Fingerprint: os.Getenv("TRANSMITTER_HUB_FINGERPRINT"),
		DockerSock:  os.Getenv("TRANSMITTER_DOCKER_SOCK"),
		StateDir:    env("TRANSMITTER_STATE_DIR", agent.DefaultStateDir()),
	})
}
