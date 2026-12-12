// Command transmitter runs either the hub (web panel + relay) or an agent.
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
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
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
	fmt.Fprintln(os.Stderr, "kullanım: transmitter hub | agent [--env dosya] | version  (yapılandırma TRANSMITTER_* ortam değişkenleriyle; bkz. README.md)")
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func runHub(ctx context.Context) error {
	port, _ := strconv.Atoi(env("TRANSMITTER_PUBLIC_PORT", "443"))
	domain := os.Getenv("TRANSMITTER_DOMAIN")
	// A domain means the hub owns 443 itself and is addressed by name.
	listen, publicURL := ":8443", ""
	if domain != "" {
		listen, publicURL = ":443", "wss://"+domain+":443"
	}
	publicURL = env("TRANSMITTER_PUBLIC_URL", publicURL)
	// With a configured address the hub's own public IP is irrelevant, so the
	// lookup is off unless asked for explicitly.
	ipURL := "https://api.ipify.org"
	if publicURL != "" {
		ipURL = ""
	}
	h, err := hub.New(hub.Config{
		Listen:          env("TRANSMITTER_LISTEN", listen),
		PanelListen:     os.Getenv("TRANSMITTER_PANEL_LISTEN"),
		DataDir:         env("TRANSMITTER_DATA_DIR", "data"),
		AdminPassword:   os.Getenv("TRANSMITTER_ADMIN_PASSWORD"),
		TLSCert:         os.Getenv("TRANSMITTER_TLS_CERT"),
		TLSKey:          os.Getenv("TRANSMITTER_TLS_KEY"),
		LocalAgent:      env("TRANSMITTER_LOCAL_AGENT", "home"),
		PublicPort:      port,
		PublicIPURL:     env("TRANSMITTER_PUBLIC_IP_URL", ipURL),
		PublicURL:       publicURL,
		Domain:          domain,
		ACMEEmail:       os.Getenv("TRANSMITTER_ACME_EMAIL"),
		ACMEDirectory:   os.Getenv("TRANSMITTER_ACME_DIRECTORY"),
		DistDir:         env("TRANSMITTER_DIST_DIR", "dist"),
		Image:           env("TRANSMITTER_IMAGE", "ghcr.io/drs0me1/transmitter:"+buildinfo.Version),
		BootstrapAgents: os.Getenv("TRANSMITTER_BOOTSTRAP_AGENTS"),
		DockerSock:      os.Getenv("TRANSMITTER_DOCKER_SOCK"),
		TrustedProxy:    os.Getenv("TRANSMITTER_TRUSTED_PROXY"),
	})
	if err != nil {
		return err
	}
	return h.Run(ctx)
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
		HubURL:             os.Getenv("TRANSMITTER_HUB_URL"),
		Name:               os.Getenv("TRANSMITTER_AGENT_NAME"),
		Token:              os.Getenv("TRANSMITTER_TOKEN"),
		Fingerprint:        os.Getenv("TRANSMITTER_HUB_FINGERPRINT"),
		InsecureSkipVerify: os.Getenv("TRANSMITTER_INSECURE_SKIP_VERIFY") == "1",
		DockerSock:         os.Getenv("TRANSMITTER_DOCKER_SOCK"),
		StateDir:           env("TRANSMITTER_STATE_DIR", agent.DefaultStateDir()),
	})
}
