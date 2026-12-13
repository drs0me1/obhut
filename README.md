<p align="center"><img src="Data/docs/obhut-yazi.svg" alt="Obhut" height="72"></p>

<p align="center"><strong>A private download server in one command, run from a web console on your tailnet.</strong></p>

<p align="center">
  <img alt="Platform: Debian 13, Ubuntu 24.04, Ubuntu 26.04" src="https://img.shields.io/badge/platform-Debian%2013%20%7C%20Ubuntu%2024.04%20%7C%2026.04-1F6F8B">
  <img alt="Access: Tailscale only" src="https://img.shields.io/badge/access-Tailscale%20only-1F6F8B">
  <img alt="Stack: Bash, Python standard library, Podman" src="https://img.shields.io/badge/stack-Bash%20%C2%B7%20Python%20stdlib%20%C2%B7%20Podman-1F6F8B">
</p>

**Obhut** (German for *safekeeping*) turns a clean Debian or Ubuntu LTS server into a download server on
your tailnet: qBittorrent in a container, the downloads shared over WebDAV (for a player such as Infuse),
a Git server (Gitea), a tunnel hub for your own agents, a Tailscale exit node, WireGuard, local names, a
persistent firewall and **Konsol**, a web console. Everything is reachable from your own devices over
Tailscale only; from the internet the server admits SSH, the VPN transports, the tunnel hub's agent port
(TCP 443) and, only while you switch it on, the torrent port. The console and
the installer speak Turkish; the documentation is in English.

## What Obhut is

Obhut is one fixed set of services, nothing to add or remove:

- **İndirme:** qBittorrent, one of the server's two containers, run by Podman under a fixed systemd unit. Its
  image is pinned by digest and updated only when you confirm; it saves into `/srv/downloads` as the same
  account the file services use, reaches only the internet, and its web interface is opened at
  `http://indir.<domain>` from your tailnet.
- **Dosyalar:** the server's folders under `/srv` with a trash, a text editor and RAR extraction
  ("Buraya çıkar"), and per-folder **WebDAV** accounts (read-only or read-write, with expiry) for your
  players.
- **Git:** Gitea, the second container, pinned by digest like qBittorrent, at `http://git.<domain>` from
  your tailnet.
- **Bağlantı:** the server is a Tailscale exit node; WireGuard networks (installed turned off) give other
  devices a way out to the internet; dnsmasq answers your local names; the tunnel hub (Transmitter) carries
  your agents' tunnels, which can also reach the Git server.
- **Konsol**, the firewall, Caddy, the encrypted backup and the health, repair and update tools around them.

Generation 3 (this tree) installs only on a clean operating system; a server that ran an older Obhut,
generation 2 included, must be reinstalled from scratch.

## What you get

- **One-line install and safe re-runs.** A staged Bash installer, from packages to a final
  verification; running it again is safe. Konsol offers new builds of the same generation from this
  repository and installs them on confirmation.
- **Private by design.** Konsol (`panel.<domain>`), qBittorrent's interface (`indir.<domain>`) and WebDAV
  (`paylas.<domain>`) are served by Caddy and dnsmasq on the Tailscale address only. Konsol has no
  password: only another device of your tailnet gets in.
- **Downloads.** Start, stop or restart qBittorrent, open its torrent port to the internet with one
  switch, check for a newer image and update it, read its log.
- **Files and sharing.** Storage at a glance, the server folders with a trash, a text editor and RAR
  extraction, and per-folder WebDAV accounts over Tailscale.
- **WireGuard built in.** Up to ten networks with devices, QR codes and profiles; WireGuard devices reach
  only the internet, never the server's services.
- **Changes you can take back.** Opening WireGuard must be confirmed from Tailscale within 60 seconds (a
  domain change within five minutes), or the server rolls it back on its own; closing commits at once.
  "Denetle ve onar" checks and repairs 21 areas.

## What it does not do

- No other applications: there is no app store, catalogue or Compose file; qBittorrent and Gitea are the
  only containers.
- No public names (except an optional name for the tunnel agents and WireGuard devices), certificates or
  sharing over the internet; no port forwarding through your router
  (qBittorrent's UPnP is off).
- No accounts in Konsol; your tailnet's access rules decide who manages the server.
- No Docker, no automatic image updates, no self-healing loop: repair runs when you ask for it.

## How it works

```mermaid
flowchart LR
  you["Your devices<br/>(Tailscale)"] -->|"panel, indir, paylas"| caddy
  net(("Internet")) -.->|"torrent port, only while open"| guard
  subgraph server["Debian / Ubuntu server"]
    caddy["Caddy<br/>tailnet address · device check"]
    caddy --> konsol["Konsol backend<br/>root, Unix socket"]
    caddy --> files["Files backend<br/>unprivileged"]
    caddy --> dav["WebDAV<br/>per-folder accounts"]
    caddy --> qbt["qBittorrent<br/>Podman, 127.0.0.1"]
    guard["Container guard"] --> qbt
  end
```

Caddy serves Konsol, qBittorrent's interface and WebDAV on the Tailscale address. Before every Konsol and
qBittorrent request it asks the root backend, which listens on a Unix socket and never on a TCP port,
whether the client is another Tailscale device. Files and WebDAV run as an unprivileged account on
loopback; qBittorrent's interface listens on a `127.0.0.1` port, and its torrent port is published on the
internet address only while you switch it on, through the container guard. The container reaches only
the internet. dnsmasq answers the local names for your tailnet; the firewall admits SSH, Tailscale,
WireGuard and nothing else.

## Requirements

- A clean **Debian 13**, **Ubuntu 24.04 LTS** or **Ubuntu 26.04 LTS** server, root access and an SSH
  terminal (the installer asks one question and one confirmation).
- A **Tailscale** account: the installer prints a login link to approve the server.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/drs0me1/obhut/main/kur.sh | sudo bash
```

1. `kur.sh` downloads this repository (`main`, or `KUR_REF=<commit|tag|branch>`; `KUR_URL` takes an
   archive of a tree that is not on GitHub yet), places the runtime files in
   `/root/debian-server-installer` and starts the installer on your terminal.
2. A first install asks for a local domain (e.g. `ev` gives `panel.ev`), shows a summary and waits
   for `E`; approve the Tailscale login link it prints. The first install downloads qBittorrent's image.
3. In the Tailscale admin console, add the server's Tailscale IP as a nameserver restricted to your
   domain and approve it as an exit node (the summary lists the steps).
4. Open `http://panel.<domain>` from any device on your tailnet.

**Update:** Konsol → Sistem → Güncellemeler shows *Güncelle* when `main` carries a newer build of the
same generation; `sudo obhut guncelle` and running the install line again work too. qBittorrent's image
is updated from Konsol → Servisler → İndirme. **Repair:** Konsol → Sistem → Sağlık, `sudo obhut onar` on the server,
or `onar.command` from a Mac when Konsol cannot be reached; `sudo obhut durum` shows the server's state
over SSH. Konsol can be installed as an app from the browser.

## Konsol at a glance

| Section | What you do there |
|---|---|
| **Genel** (Overview) | What needs attention, the services, the shares, the connections and the server at a glance |
| **Servisler** (Services) | İndirme (qBittorrent: state, start, stop, restart, the torrent port, the image and its update, the log, the link to its own interface) and Git (Gitea: state, start, stop, restart, the link) |
| **Dosyalar** (Files) | Sunucu klasörleri (with "Buraya çıkar" on a RAR archive), Çöp kutusu, **Paylaşımlar** (one WebDAV account per folder, read-only or read-write, expiry), Depolama |
| **Bağlantı** (Connections) | Tailscale, WireGuard (networks, devices, QR codes and profiles), Yerel adlar (local names and the domain), Genel ad (the public name tunnel agents and WireGuard devices dial), Tüneller |
| **Sistem** (System) | Sağlık (health and repair), Güncellemeler, Sunucu (with reboot), Yedek (take and download a backup) |

## Repository structure

| Path | Role |
|---|---|
| `kur.sh` | Server bootstrap: downloads a version, places the runtime files, starts the installer |
| `onar.command`, `yedek.command` | Mac helpers over SSH: check and repair; take, download and restore a backup |
| `Data/install.sh`, `Data/common.sh` | The installer (packages, Tailscale, firewall, Caddy and dnsmasq, Konsol, the built-ins, the download service, verification) and its helpers |
| `Data/config/defaults.env` | Ports, paths and chain names, defined once |
| `Data/templates/`, `Data/systemd/` | Caddy and dnsmasq templates; units, timers and drop-ins |
| `Data/scripts/` | Server tools: firewall, WireGuard (`master-wg`), repair, update, `obhut` |
| `Data/panel/` | Konsol's root backend (Python standard library) and its modules: the download service, the container guard, settings, shares and WebDAV, WireGuard, health |
| `Data/files-panel/` | The unprivileged file backend (with RAR extraction) |
| `Data/console/` | The editor bundle and the marks; `console/yeni/` holds Konsol's committed build |
| `Data/tools/` | Build sources, not shipped: the text editor bundle and Konsol's interface (Vue 3 + TypeScript) |
| `Data/tests/` | Bats, Python, browser and isolated Linux suites |
| `Data/docs/` | Behaviour contract, architecture, design decisions, the generation 3 plan, the API description |

## Security model

- **The tailnet is the management path.** Tailscale authenticates devices; Konsol and qBittorrent's
  interface admit only another device of your tailnet and ask for no password.
- **One opening, on request.** The torrent port is closed until you switch it on; the container guard
  lets in exactly that port and nothing else from the internet.
- **A contained download service.** No privileged mode, devices or host namespaces; one folder from
  `/srv`; the container reaches the internet only, not the server, the tailnet or private networks; its
  log is shown without lines that carry a password.
- **Strict web gates:** a Content Security Policy without inline code or external loads, a same-origin
  header on every API call, Host checks and no-store replies; the backend answers only the routes in its
  table.
- **Reversible network changes:** an independent server-side timer rolls back a WireGuard opening or a
  domain change that is not confirmed. Irreversible actions need a typed confirmation; WebDAV passwords
  are kept as scrypt hashes.

## Documentation

| Document | Contents |
|---|---|
| [Behaviour contract](Data/docs/contract.md) | What the installer and Obhut do and refuse (authoritative) |
| [Architecture](Data/docs/architecture.md) | Layout, components and data flow |
| [Design decisions](Data/docs/design-decisions.md) | Why each non-obvious choice was made (`DD-*`, [index](Data/docs/decisions-index.md)) |
| [Generation 3](Data/docs/nesil-3.md) | How this generation was planned: its decisions and phases |
| [The rebuild](Data/docs/rebuild.md) | How generation 2 was built |
| [Konsol's API](Data/docs/konsol-api.json) | OpenAPI description generated from the backend's route table |
| [Folder shares](Data/docs/folder-shares.md) | WebDAV limits and what to tell recipients |
| [OKUBENI.txt](Data/OKUBENI.txt) | Step-by-step usage notes in Turkish |
| [Tests](Data/tests/README.md) | How to run each suite and what it covers |
| [Changelog](Data/CHANGELOG.md) | Changes per release and build |

## Development

```bash
cd Data
bats tests
shellcheck -x -s bash ../kur.sh install.sh common.sh scripts/*
python3.13 -m unittest discover -s tests -p 'test_*.py'
```

Versions follow semantic versioning and are tagged `vX.Y.Z` (`OBHUT_SURUM` in `Data/install.sh`):
every behavioural change raises the build number (`V2_VERSION`) that servers compare when Konsol
offers an update, and the version with it (a fix the last number, a new or changed behaviour the
middle one; the first is the generation). Browser, Linux and live suites are described in
[`Data/tests/README.md`](Data/tests/README.md). Konsol's interface is rebuilt with
`npm ci && npm run derle` in `Data/tools/konsol-ui`; a test checks that the committed build matches
its sources. `kur.sh` installs whatever `main` holds, so `main` stays installable after every push.
Working rules for contributors and assistants: [`CLAUDE.md`](CLAUDE.md).
