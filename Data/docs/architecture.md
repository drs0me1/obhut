# Architecture

**Status:** the layout and data flow of Obhut generation 3, as the tree under `Data/` builds it. Read
[`contract.md`](contract.md) first: it says *what* Obhut does and refuses; this document says *where each
part lives* and *how data moves*. Rationale is in [`design-decisions.md`](design-decisions.md); how
generation 3 was cut from generation 2 is in [`nesil-3.md`](nesil-3.md). The newcomer's entry point is the
repository's [`README.md`](../../README.md).

Bare paths are relative to `Data/`. Keys in capitals are declared once in `config/defaults.env`.

## Contents

1. [Layers](#1-layers)
2. [One owner per fact](#2-one-owner-per-fact)
3. [The repository](#3-the-repository)
4. [Files and folders on the host](#4-files-and-folders-on-the-host)
5. [Processes and units](#5-processes-and-units)
6. [Data flows](#6-data-flows)
7. [Locks and jobs](#7-locks-and-jobs)
8. [Decision ownership](#8-decision-ownership)
9. [OS-divergence inventory](#9-os-divergence-inventory)
10. [Verification layers](#10-verification-layers)

---

## 1. Layers

| Layer | Contents |
|---|---|
| Who connects | This server (loopback and Konsol's socket), Tailscale devices, WireGuard devices (to the internet only), the internet (SSH, Tailscale, WireGuard, the torrent port, the tunnel hub's agents on `TUNEL_PORT`) |
| Gate | The firewall (`MASTER-SETTINGS`, `MASTER-INPUT`, WireGuard's `MASTER-FORWARD`/`MASTER-NAT`, the container guard's nft table), Caddy (local names, Konsol's device check), dnsmasq (local names) |
| Obhut | Konsol (the built interface, the root backend on a socket, `sudo obhut`), the download service (`master_indirme.py`), the Git server (`master_git.py`, **DD-301**), Files (the file backend with RAR extraction), folder WebDAV, WireGuard (`master-wg`), the settings transaction, health and repair (`master-onar`), update (`master-guncelle`), the tunnel hub (`master-tunel`, **DD-299**, **DD-300**), the backup (`obhut yedek`, `master_yedek.py`, **DD-306**) |
| The container | qBittorrent under one Quadlet unit, on its own bridge `INDIRME_BRIDGE` |
| Base | Debian 13, Ubuntu 24.04 or 26.04; `kur.sh` → `install.sh`; Tailscale; Podman |

```
              operator (SSH: kur.sh, sudo obhut)          Tailscale devices             internet
                         │                                       │                         │
                         ▼                                       ▼                         ▼
                 install.sh stages 0–7                  dnsmasq (lo, tailscale0)    MASTER-INPUT (SSH, UDP)
                         │                                       │                 the guard's torrent permit ──┐
     ┌───────────────────┼─────────────────────┐                 ▼                                              │
     ▼                   ▼                     ▼        Caddy :80 on TAILSCALE_IPV4                             │
 config.env          state.env           units, files          │  forward_auth /cihaz-denetle (device check)   │
 (choices)       (detected facts)        rendered once          ├─ panel. /api/konsol/* ──► master-panel (Unix socket, root)
                         │                                      ├─ panel. /api/*        ──► master-files-panel (127.0.0.1)
                         ▼                                      ├─ panel. pages         ──► CONSOLE_WEB_DIR     │
          firewall, Caddy, dnsmasq, backends                    ├─ indir.               ──► 127.0.0.1:INDIRME_WEB_PORT ──► qBittorrent
                                                                └─ paylas., :SHARE_PORT ──► master-paylasim (127.0.0.1)   ▲
                                                                                                                │         │
                                                                                         WAN_IPV4:INDIRME_TORRENT_PORT ───┘
```

## 2. One owner per fact

- **Ports, paths, chain names and limits of the base:** `config/defaults.env`, written into `state.env`.
  A literal repeated elsewhere is a bug.
- **Konsol's request and reply shapes:** the route table in `panel/master_api.py`; `docs/konsol-api.json`
  and `tools/konsol-ui/src/api/sema.ts` are generated from it.
- **The download service:** `master_indirme.py` from `state.env` and `INDIRME_STATE_DIR` (the pinned
  image, the torrent marker, the last update's result). Its units and the guard's rules are derived from
  them, never edited by hand; qBittorrent's own settings in `INDIRME_CONFIG_DIR` are seeded once and then
  qBittorrent's.
- **Confirmed choices** (DNS records and forwarding, the local domain): `SETTINGS_FILE`, written only by
  the settings transaction.
- **Folder accounts and policies:** `SHARE_STATE_FILE`, written only by `master_shares.py`.
- **WireGuard:** `WG_CONF_DIR` (networks file, stopped marker, per-network configuration and profiles),
  written only by `master-wg`.
- **Who may use Konsol:** the tailnet's policy; Obhut keeps no account.

## 3. The repository

### 3.1 Layout

```
.
├── kur.sh                  server bootstrap: downloads the archive, places the runtime tree, starts install.sh (DD-228)
├── onar.command            "Denetle ve onar" over SSH (macOS; DD-239)
├── yedek.command           the backup over SSH: take and download, upload and restore (macOS; DD-306)
├── kurulum/                Git-ignored: kurulum.env (SSH_HOST) and downloaded backups
├── README.md, CLAUDE.md    entry points
├── .cursor/rules/          working rules for assistants (not shipped)
└── Data/
    ├── install.sh          orchestrator: gates, the domain, stages 0–7, summary
    ├── common.sh           logging, die, root and OS gates, the lock, bounded retry, atomic writes, templates
    ├── config/             defaults.env (single source of truth); kurulum.env.example (the Mac's SSH host)
    ├── templates/          Caddyfile, dnsmasq.conf, paylasim.caddy, paylasim-dnsmasq.conf, indirme.caddy,
    │                       indirme-dnsmasq.conf, git.caddy, git-dnsmasq.conf
    ├── scripts/            firewall.sh (→ master-firewall), master-wg, refresh-tailnet-config, wait-tailnet-addr,
    │                       tailscale-udp-gro, master-guncelle, master-onar, obhut
    ├── systemd/            units, timers and the wg-quick@ drop-in
    ├── panel/              the root backend master-panel and its modules (below)
    ├── files-panel/        master-files-panel (the file backend)
    ├── console/            the editor bundle, the marks and yeni/ (Konsol's committed build)
    ├── tools/konsol-ui/    Konsol's Vue 3 + TypeScript + Vite sources (not shipped)
    ├── tools/duzenleyici/  the CodeMirror 6 editor bundle's sources (not shipped)
    ├── tools/transmitter/  the tunnel hub's and agents' Go sources and derle.sh (not shipped; DD-299)
    ├── transmitter/        the built hub and agent programs with SHA256SUMS and kaynak.sha256
    ├── tests/              bats, Python, browser and Linux suites (not shipped; tests/README.md)
    ├── docs/               contract, architecture, design decisions, folder shares, the generation 3 plan,
    │                       generation 2's record (rebuild.md), API, archive/
    ├── CHANGELOG.md        change history (not shipped)
    └── OKUBENI.txt         the operator's Turkish notes (not shipped)
```

`kur.sh` places only `install.sh`, `common.sh`, `config`, `templates`, `scripts`, `systemd`, `panel`,
`files-panel` and `console` on the host, under `/root/debian-server-installer`.

### 3.2 One sentence per file

| File | Job | Deliberately does not know |
|---|---|---|
| `install.sh` | The gates, the domain question, the stages in order, the summary | What a firewall rule or a Caddy directive looks like |
| `common.sh` | Logging, `die`, `require_root`, `require_supported_os`, `acquire_lock`, `retry`, `atomic_write`, `render_template` | Any fact of the stack |
| `config/defaults.env` | Every base constant once | How any of them is used |
| `templates/Caddyfile` | The admin socket, proxy logging, the site `panel.<domain>` (device check, socket, file backend, pages and headers), `import CADDY_MODULES_DIR/*.caddy` | The Tailscale address (read as `{$TAILSCALE_IPV4}` at start) |
| `templates/dnsmasq.conf` | The resolver on `lo` and `tailscale0` and the base name `panel.` | The current address (`bind-dynamic` and `interface-name` follow it) |
| `templates/paylasim.caddy`, `templates/paylasim-dnsmasq.conf` | WebDAV's tailnet site (`paylas.` and `TAILSCALE_IPV4:SHARE_PORT`) and its name | Folders and accounts |
| `templates/indirme.caddy`, `templates/indirme-dnsmasq.conf` | The download service's site `indir.` (device check, then `127.0.0.1:INDIRME_WEB_PORT`) and its name | qBittorrent's settings |
| `templates/git.caddy`, `templates/git-dnsmasq.conf` | The Git server's site `git.` (device check, then `127.0.0.1:GIT_WEB_PORT`) and its name | Gitea's settings |
| `scripts/firewall.sh` → `master-firewall` | `apply` and `--check` of the project chains, the tailnet allowlist, WireGuard's rules from its registry and the container guard | Other software's chains; the Tailscale address (it matches the interface) |
| `scripts/master-wg` | WireGuard networks and peers, profiles and QR codes, start and stop as a whole; the settings worker's caller mode | Installer input; anything on the Mac |
| `scripts/refresh-tailnet-config` | Tailscale address changes into `state.env` and a Caddy restart; the firewall watchdog, failed Caddy and WireGuard recovery | General health, file drift |
| `scripts/wait-tailnet-addr` | Caddy's `ExecStartPre`: wait until `tailscale0` carries the state's IPv4, fail fast on a stale one | Caddy's configuration |
| `scripts/tailscale-udp-gro` | The two ethtool flags on the default-route interfaces | Tailscale itself |
| `scripts/master-guncelle` | The update unit's work: the pinned commit's `kur.sh` in update mode, its result file | Which version to offer |
| `scripts/master-onar`, `panel/master_onar.py` | Denetle ve onar: 21 fixed steps, a report, journal lines | Anything a step does not name |
| `scripts/obhut`, `panel/master_obhut.py` | `sudo obhut`: state and recovery through Konsol's socket | TCP, a shell, timed confirmations |
| `panel/master-panel` | The root backend on `PANEL_SOCKET`: gates, the device check, the route table's handlers, read models, the resource sampler, worker dispatch | Static pages; any TCP listener; system writes (workers do them) |
| `panel/master_api.py` | The route table with request and reply shapes; OpenAPI and TypeScript generation | The handlers |
| `panel/master_settings.py` | The settings transaction (`dns`, `domain`, `wireguard`): validate, plan, apply, confirm, roll back, the guard; the DNS projection and the tailnet allowlist for the firewall | Arbitrary commands; secrets |
| `panel/master_indirme.py` | The download service: its two Quadlet files, qBittorrent's seed settings, pull and pin, the torrent switch, the image check and update, the read model and the log filter; the guard's input row | Any other container |
| `panel/master_git.py` | The Git server (DD-301): its two Quadlet files, pull and pin of the release tag, the locked `app.ini` only where none exists, its row for the container guard, the start/stop worker and the view (state, version, repository count) |
| `panel/master_yedek.py` | The backup and its restore (DD-306): the encrypted file, the clean-install check, placing the files, the check after a restore; Konsol's run (`al`, as `YEDEK_UNIT`), the listing and the job's progress | A schedule, a restore from Konsol, Tailscale's identity |
| `panel/master_shares.py` | The folder-share registry (schema 5) and its changes, with the restart and its rollback; the 30 s guard that finishes an interrupted change | Plain passwords |
| `panel/master_webdav.py` | The unprivileged WebDAV server on `127.0.0.1:SHARE_PORT` | The registry's writer |
| `panel/master_olaylar.py` | One producer for every Server-Sent Events stream | Topics' content |
| `panel/master_update.py` | The update offer (GitHub, generation, build number) and the update unit's state | Installer code |
| `panel/master_tunel.py` | Konsol's client for the tunnel hub's management socket `TUNEL_SOCKET`: machines and tunnels, the hub's refusals passed through, a new machine's token kept from the browser; the public name (DD-305) that `obhut genel-ad` and Bağlantı → Genel ad set | The hub's agent port; tunnels themselves |
| `panel/master_wireguard.py` | Konsol's WireGuard routes over `master-wg`; the `wireguard` settings section's checks and plan text | Keys in listings |
| `panel/master_container_network.py` | The container guard's nft table (the download service's bridge, its torrent permit, and WAN DNAT to any other container dropped, **DD-294**): apply and exact check | Netavark's NAT; other tables |
| `panel/master_container_binds.py` | The unit's `ExecStartPre`/`ExecStopPost`: pin the downloads folder onto its anchor | Which folder is bound (the unit names it) |
| `panel/master_permissions.py` | The installer's descriptor-pinned folder creation and selective owner/mode repair (run from the tree) | Symlinks, special or multiply linked files |
| `files-panel/master-files-panel` | The file API for `SERVER_ROOT` as the Files account, the trash, the editor's saves and RAR extraction with `lsar`/`unar` | Shares, credentials, WireGuard |
| `console/yeni/`, `tools/konsol-ui/` | Konsol's interface: Genel, Servisler (İndirme, Git), Dosyalar, Bağlantı, Sistem, the pending banner; `kaynak.sha256` ties the build to the sources | Inline code, external loads |
| `console/duzenleyici.js`, `tools/duzenleyici/` | The text editor, loaded when the first file opens | Requests of its own |
| `systemd/` | Ordering, coupling, restart and schedules | The scripts they start |

### 3.3 Placeholder convention

Templates use `__NAME__` tokens, never `${NAME}` (systemd expands it) or `{$NAME}` (Caddy expands it at
start from `state.env`). `render_template` substitutes, writes a temporary file, sets the mode and renames
it; an unfilled token is a hard error. `master_indirme.py` writes its two units from `state.env` itself,
not from a template.

---

## 4. Files and folders on the host

### 4.1 `config.env` and `state.env`

| | `config.env` (`CONFIG_FILE`) | `state.env` (`STATE_FILE`) |
|---|---|---|
| Holds | `LOCAL_DOMAIN`, `TIMEZONE`, the optional public name `GENEL_AD` (**DD-305**) | Detected facts (WAN interface and addresses, Tailscale addresses, OS identity, kernel) and every runtime constant the tools read (ports, paths, chains, WireGuard defaults, the download service's keys, limits, the generation, the versions) |
| Written by | the installer, once per run; `obhut genel-ad` (`GENEL_AD` only) | the installer each run; `refresh-tailnet-config` (Tailscale addresses only); the settings worker (`LOCAL_DOMAIN` only, on a confirmed rename) |
| Read by | the installer; `master-tunel` (`EnvironmentFile=`), `master-wg` and Konsol's WireGuard view (`GENEL_AD`) | the firewall, Caddy (`EnvironmentFile=`), every backend, worker and tool |
| Secrets | none | none |

`state.env` must parse in bash and in systemd: plain `KEY=value`, lists in double quotes. It holds current
facts only; the WAN address is detected again on every run.

### 4.2 The host layout

| Path (key) | Written by | Contents |
|---|---|---|
| `/root/debian-server-installer` | `kur.sh` | the runtime tree the installer runs from |
| `/etc/master-stack/` (`STATE_DIR`) | installer | `config.env`, `state.env` (0600), `nesil` (`NESIL_FILE`) |
| `SETTINGS_FILE` (`ayarlar.json`), `SETTINGS_PENDING_FILE` (`ayarlar-bekleyen.json`) | settings worker | confirmed choices; the pending change with its file snapshots (root only) |
| `SHARE_STATE_FILE` (`webdav.json`, `.pending`) | `master_shares.py` | folder accounts (scrypt), connection policies, folder identity; 0600 |
| `INDIRME_STATE_DIR` (`/etc/master-stack/indirme/`, 0700) | `master_indirme.py` | `imaj` (the pinned `repo@sha256:…`), `torrent-acik` (the switch), `guncelleme.json` (the last image update) |
| `INDIRME_CONFIG_DIR` (`/var/lib/master-stack/indirme/`, 0750, the Files account) | `master_indirme.py` (seed), qBittorrent | qBittorrent's `/config`: `qBittorrent/qBittorrent.conf` and its own state |
| `KONTEYNER_BIRIM_DIR` (`/etc/containers/systemd/`) | `master_indirme.py`, `master_git.py` | `master-indirme.container`, `master-indirme.network`, `master-git.container`, `master-git.network` |
| `GIT_STATE_DIR` (`/etc/master-stack/git/`, 0700) | `master_git.py` | `imaj` (the tag and the pinned `repo@sha256:…`) |
| `YEDEK_DIR` (`/var/backups/obhut/`, 0700 root) | `master_yedek.py` | the newest `YEDEK_TUT` backups (`obhut-yedek-*.tar.zst.gpg`, 0600) with their `.sha256`, Konsol's last run (`.durum.json`) and, during a restore, its private staging folder |
| `GIT_DATA_DIR` (`/var/lib/master-stack/git/`, 0750, `GIT_ACCOUNT`) | Gitea | Gitea's `/data`: `gitea/conf/app.ini` (never shown), the SQLite database, `git/repositories`, LFS, packages |
| `/var/lib/containers/storage/` | Podman | the pinned image and its layers |
| `TUNEL_LIB_DIR` (`/usr/local/lib/master-stack/transmitter/`) | installer (`ensure_tunel`) | the hub's program and the agents' programs it hands out, with `SHA256SUMS` |
| `/var/lib/master-tunel/` (the unit's `StateDirectory`) | the tunnel hub | `state.json` (machines with token hashes, tunnels, display names), `tls/` (its self-signed certificate that agents pin) |
| `TUNEL_SOCKET` (`/run/master-tunel/yonetim.sock`, 0600 in a 0700 folder) | the tunnel hub | management, opened only by Konsol's root backend |
| `KONTEYNER_BAGLAMA_DIR/<unit>/<hash>` | `master_container_binds.py` | the bind anchor of the running service; recreated at every start, gone at reboot |
| `CADDYFILE` (`/etc/caddy/Caddyfile`) | installer | the base Caddyfile |
| `CADDY_MODULES_DIR` (`/etc/caddy/moduller/`) | installer | `paylasim.caddy`, `indirme.caddy`, `git.caddy` |
| `DNSMASQ_CONF_DIR` (`/etc/dnsmasq.d/`) | installer, settings worker | `local-services.conf` (`DNSMASQ_CONF_FILE`), `modul-paylasim.conf`, `modul-indirme.conf`, `modul-git.conf`, `konsol.conf` (`SETTINGS_DNS_FILE`) |
| `CONSOLE_WEB_DIR` (`/usr/local/share/master-stack/konsol/`) | installer | Konsol's pages, nothing else |
| `SBIN_DIR` (`/usr/local/sbin/`) | installer | the scripts, `master-panel`, `master-files-panel` and every `master_*.py` module |
| `UNIT_DIR` (`/etc/systemd/system/`) | installer | the units and timers of `systemd/`; drop-ins `caddy.service.d/`, `dnsmasq.service.d/`, `wg-quick@.service.d/`, `apt-daily-upgrade.timer.d/` (`APT_UPGRADE_TIMER_DROPIN`) |
| `WG_CONF_DIR` (`/etc/wireguard/`, 0700) | installer (folder), `master-wg` | `networks` (`WG_NETWORKS_FILE`), `.durduruldu` (`WG_STOPPED_FILE`), `wgN.conf`, `clients-wgN/` |
| `WG_MODULES_LOAD_FILE`, `TCP_MODULES_LOAD_FILE` | installer | kernel modules loaded at boot |
| `SYSCTL_NETBUF_FILE`, `SYSCTL_FORWARD_FILE`, `SYSCTL_TCP_FILE` | installer | sysctl drop-ins sorting last |
| `APT_PERIODIC_FILE`, `APT_UNATTENDED_POLICY_FILE`, the Tailscale and Caddy apt sources and keyrings | installer | update policy and repositories |
| `/etc/systemd/resolved.conf.d/master-stack.conf` | installer (only where resolved runs) | `DNSStubListener=no` |
| `SERVER_ROOT` (`/srv`) | installer (folders), the Files account's services, qBittorrent | `downloads`, `media/{movies,series}`, `.cop/<id>/` + `<id>.json` (the trash) |
| `RUNTIME_DIR` (`/run/master-stack/`) | every tool | the locks of §7, short-lived temporary files |
| `PANEL_SOCKET`, `CADDY_ADMIN_SOCKET` | their services | the two Unix sockets |
| `LOG_DIR` (`/var/log/master-setup/`) | installer, `master-guncelle`, `master-onar` | `install.log`, `GUNCELLEME_DURUM_FILE`, `GUNCELLEME_LOG_FILE`, `ONARIM_DURUM_FILE` |

Two absences are decisions: there is no rendered Caddy environment file (Caddy reads `state.env`, so the
address is in one file, **DD-61**), and there is no canonical copy, generation pointer or restore manifest
of any managed file (a re-run is the repair).

---

## 5. Processes and units

### 5.1 Long-running services

| Service | User | Listens | Notes |
|---|---|---|---|
| `tailscaled` | root | Tailscale's UDP port, `tailscale0` | the package's unit |
| `caddy` | caddy | `TAILSCALE_IPV4`:80 and `:SHARE_PORT`; admin socket | package unit + drop-in (§8 of the contract) |
| `dnsmasq` | dnsmasq | `127.0.0.1:53`, the Tailscale address | package unit + drop-in |
| `master-panel` | root | `PANEL_SOCKET` | threads: the request handlers, the resource sampler (the host's CPU every 10 s), WireGuard's sampler, the event producer |
| `master-files-panel` | the Files account | `127.0.0.1:FILES_PANEL_PORT` | strict sandbox, loopback only; `lsar`/`unar` run as its children |
| `master-paylasim` | the Files account | `127.0.0.1:SHARE_PORT` | the registry as a credential |
| `master-indirme` | root (Podman); qBittorrent as `PUID`/`PGID` inside | `127.0.0.1:INDIRME_WEB_PORT`; `WAN_IPV4:INDIRME_TORRENT_PORT` while switched on | Quadlet unit, bridge `INDIRME_BRIDGE` |

### 5.2 Oneshots and timers

`master-firewall` (boot, tailscaled restarts, the torrent switch), `tailscale-udp-gro` (boot),
`wg-quick@wgN` (each enabled network), `refresh-tailnet-config` (timer, Caddy's `OnFailure`,
`master-onar`), `master-duvar-denetim` (hourly), `master-share-network` (every 30 s),
`master-settings-guard` (every 2 s while a change is pending), and the distribution's `apt-daily` timers.

### 5.3 Transient units

| Unit | Started by | Runs | Limit |
|---|---|---|---|
| settings worker (`systemd-run --wait --pipe`) | the backend | `master_settings.py apply|confirm|rollback|discard` | 150 s |
| share worker (same) | the backend | `master_shares.py save|remove` | 150 s |
| download worker (same) | the backend | `master_indirme.py baslat|durdur|yeniden-baslat|torrent-ac|torrent-kapat|denetle` | 300 s |
| Git worker (same) | the backend | `master_git.py baslat|durdur|yeniden-baslat` | 330 s |
| `INDIRME_UNIT-guncelle` | the backend | `master_indirme.py guncelle` | 2400 s |
| `GUNCELLEME_UNIT` | the backend | `master-guncelle uygula <commit> <version>` | — |
| `ONARIM_UNIT` | the backend | `master-onar --kaynak konsol [--denetle]` | — |
| `master-yeniden-baslat` | the backend | `systemctl reboot` after 5 s | — |

Each worker gets its request as JSON on standard input, never in argv, the environment or the journal.
The backend's own sandbox (`ProtectSystem=full`: `/usr`, `/boot` and `/etc` read-only except
`WG_CONF_DIR`) is why every system write leaves it for a worker unit.

---

## 6. Data flows

### 6.1 An install

```
kur.sh ── archive ──► /root/debian-server-installer ──► install.sh (under systemd-inhibit)
  stage 0  gates → domain → confirmation → NESIL_FILE, config.env
  stage 1  apt: base, Podman, WireGuard tools, unar
  stage 2  Tailscale (repository, login, preferences)
  stage 3  addresses → state.env; /srv folders and ownership
  stage 4  modules and tools → SBIN_DIR; units; WireGuard's drop-in and module
  stage 5  master-firewall (+ container guard)
  stage 6  dnsmasq files → the operator's records (project-dns) → dnsmasq --test; Caddyfile, WebDAV's and the
           download service's sites → caddy validate; CONSOLE_WEB_DIR; master-panel, master-files-panel,
           master-paylasim; master_indirme.py kur (seed, pull and pin once, units, start); the Git server's
           account and master_git.py kur (locked app.ini if none, pull and pin, units, start)
  stage 7  built-ins, the download service and the Git server proven → share timer → WireGuard networks → checks
```

### 6.2 A request through Caddy

A tailnet device asks dnsmasq for `panel.<domain>` and gets the Tailscale IPv4.

1. `forward_auth` asks `master-panel`'s socket `GET /cihaz-denetle` with the client address in
   `X-Forwarded-For` and `Host: panel.<domain>`. The backend's gate checks the Host, that the client is
   another Tailscale device and the path's segments; it answers 204 or 403 (contract §6.3).
2. `/api/konsol/*` goes to the same socket with `X-Forwarded-Host`; the backend matches the route table,
   checks the body's shape and calls the handler. Reads come from read models; writes go to a worker
   (§5.3).
3. Any other `/api/*` goes to `127.0.0.1:FILES_PANEL_PORT`.
4. Everything else is a file of `CONSOLE_WEB_DIR` with the CSP and cache headers.

`indir.<domain>` takes the same device check, then goes to `127.0.0.1:INDIRME_WEB_PORT` → the host's
output DNAT (Netavark) → qBittorrent's port 8080 on `INDIRME_BRIDGE`; qBittorrent asks no sign-in from
its own subnet. `paylas.<domain>` and `TAILSCALE_IPV4:SHARE_PORT` take no device check: WebDAV's own
accounts guard them.

The torrent port takes no Caddy: a peer reaches `WAN_IPV4:INDIRME_TORRENT_PORT`, Netavark DNATs it in
`PREROUTING`, and the container guard's forward chain lets in exactly that publication.

### 6.3 A download service action

```
İndirme ─ POST indirme/eylem {eylem} ─► systemd-run master_indirme.py <eylem> (300 s)
  baslat | durdur | yeniden-baslat → systemctl on master-indirme.service
  torrent-ac | torrent-kapat → marker → master-firewall (guard rebuilt with or without the permit)
                               → units rewritten → restart; on failure marker and guard back
İndirme ─ GET indirme/imaj ─► worker denetle: podman manifest inspect against the pinned digest
        ─ POST indirme/imaj ─► systemd-run INDIRME_UNIT-guncelle: pull → pin → units → restart → old image removed
                               → guncelleme.json; the page reads it through GET indirme
```

### 6.4 A settings change

```
Bağlantı ─ POST ayarlar/plan ─► master_settings.plan (in the backend: checks on a copy)
         ─ POST ayarlar/uygula ─► systemd-run master_settings.py apply (stdin; install/settings/state locks)
             prepare (validate, master_wireguard.section) → guard timer on → pending file + snapshots
             → wireguard: master-wg in caller mode │ domain: tokens rewritten │ dns: konsol.conf, dnsmasq
             → closing change or DNS: commit at once │ opening WireGuard: 60 s │ domain: 300 s
Pending banner ─ POST ayarlar/onayla (Tailscale only) ─► commit (SETTINGS_FILE, pending file removed)
master-settings-guard.timer (2 s) ─ deadline passed / reboot ─► rollback: WireGuard undone, files back,
             dnsmasq and Caddy reloaded
```

### 6.5 The container guard

`master-firewall apply` runs `master_container_network.py apply`: it reads the download service's row
(`master_indirme.guard_row`: its bridge, the web interface on `127.0.0.1` and, while switched on, the
torrent port on the WAN IPv4), reads the host's current WAN address when the torrent publication needs
it, builds the table (input chain: the host closed to the bridge except replies and gateway DNS; forward
chain: WAN DNAT to anything but the base's bridges dropped, egress to the internet only, same-bridge
traffic, one DNAT-exact permit per torrent publication on an address the host has, then drop), replaces
the table in one nft transaction and compares the result exactly. `master-firewall --check` and the
unit's `ExecStartPre` run the same comparison without writing; a unit that finds the guard missing fails
and is retried every 10 s.

### 6.6 Address changes

`refresh-tailnet-config` reads `tailscale0`'s addresses after `tailscale wait`, rewrites only
`TAILSCALE_IPV4`/`TAILSCALE_IPV6` in `state.env` under `state.lock` and restarts Caddy. dnsmasq and the
firewall match the interface by name and need nothing. The WAN address is not tracked live (contract
§5.3).

### 6.7 Folder WebDAV

```
Dosyalar → Paylaşımlar ─ POST paylasim/kaydet|kaldir ─► systemd-run master_shares.py (stdin;
    install.lock + paylasim.lock; refused while a settings change is pending)
  → registry .pending snapshot → webdav.json (0600) → restart master-paylasim (wait for its 401)
  → snapshot removed; on failure the old registry comes back
master-paylasim (Files account) ◄─ LoadCredential registry ─ systemd
  127.0.0.1:SHARE_PORT          ◄─ Caddy paylas.<domain>, TAILSCALE_IPV4:SHARE_PORT
```

### 6.8 RAR extraction

```
Sunucu klasörleri ─ POST /api/extract {path} ─► master-files-panel (Files account)
  lsar -j: encrypted, unreadable, empty, > EXTRACT_MAX_ENTRIES or no room → refused, nothing written
  → background thread: unar into .cikar-<hex> beside the archive (RLIMIT_FSIZE = free space, 6 h)
  → links and special files dropped, modes 0775/0664 → the one item renamed into place under a free name
GET /api/extract ─► the job's state (one job at a time)
```

---

## 7. Locks and jobs

| Lock | Taken by | Wait |
|---|---|---|
| `RUNTIME_DIR/install.lock` | the installer (the whole run); the settings worker; the share manager and its guard; `master-wg` (unless in caller mode); probed by `kur.sh` | installer 5 s; settings and shares fail at once ("biraz sonra yeniden deneyin"; the guard skips its round); `master-wg` 10 s; `kur.sh` refuses |
| `RUNTIME_DIR/settings.lock`, `state.lock` | the settings worker; `state.lock` also `refresh-tailnet-config` | non-blocking; the refresh leaves the round |
| `RUNTIME_DIR/paylasim.lock` | the share manager (change, guard) | non-blocking |
| `RUNTIME_DIR/firewall.lock` | `master-firewall` (the torrent switch reaches the guard through it) | 5 s |
| `RUNTIME_DIR/onarim.lock` | `master-onar` | 120 s for a requested run, none for the hourly check |

Order: `install.lock` first, then the specific lock. The pending settings change is itself a gate: the
installer, share changes and every `master-wg` verb that changes WireGuard's state or the files the plan
restores (`net-add`, `net-remove`, `net ac|kapat`, `net-settings`, `reset`, `durdur`, `baslat`; outside the
caller mode, which accepts only the worker's own change while it is applied or rolled back) refuse while it
exists; the peer verbs do not.

Jobs: the backend starts the update, the repair and the image update as named transient units, one of each
at a time; the `islemler` topic shows the update and the repair while they run and for two minutes after.
A RAR extraction is the file backend's own single job.

---

## 8. Decision ownership

| Question | Single answerer |
|---|---|
| What are the WAN and Tailscale addresses? | `install.sh` (write), `refresh-tailnet-config` (Tailscale update) |
| Is the firewall policy in force? | `master-firewall --check` |
| Is the container guard in force? | `master_container_network.py --check` (inside `master-firewall --check` and the unit's `ExecStartPre`) |
| Has the Tailscale address changed? | `refresh-tailnet-config` |
| May this port be taken? | `config/defaults.env` for the base; `master_wireguard` and `master-wg` for a new network |
| Which image does the download service run? | `INDIRME_STATE_DIR/imaj`, changed only by `master_indirme.py kur` (first pin) and `guncelle` |
| Is the torrent port open? | the marker `INDIRME_STATE_DIR/torrent-acik`, and the guard's permit for an address the host has |
| Is a service healthy? | nobody continuously: systemd's `Restart=`; Konsol's Sağlık only reports; `master-onar` on request |
| Has a managed file drifted? | nobody: a re-run is the repair |
| Is the stack working end to end? | stage 7, once per run |

---

## 9. OS-divergence inventory

Every point where behaviour depends on the distribution is marked in `install.sh` with
`# OS-DIVERGENCE: <slug>` and listed here; `bats` asserts that the two sets are equal. Prefer capability
probes; use distribution identity only to pick repository suites (**DD-102**, **DD-104**).

<!-- OS-DIVERGENCE-INVENTORY:BEGIN -->

| Slug | Kind | Affects | What differs | DD |
|---|---|---|---|---|
| `tailscale-repo-suite` | identity-derived | both | apt suite and keyring URL come from `OS_ID`/`OS_CODENAME`; both vendors publish the same URL shape | DD-102 |
| `ufw-gate` | probe | ubuntu in practice | ufw active is a fail-closed stop; no package, no-op | DD-102 |
| `netfilter-binaries` | probe | debian | a minimal Debian image ships no `iptables`; stage 0 checks only what exists, stage 1 makes it mandatory | DD-108 |
| `needrestart-suspend` | probe-free no-op | ubuntu | `NEEDRESTART_SUSPEND=1`; Debian has no needrestart, so the variable is unread | DD-103 |
| `resolved-stub` | probe | ubuntu in practice | `DNSStubListener=no` written only when resolved is active; on Debian the whole block is skipped and no drop-in is created. Ubuntu 26.04 / systemd 259 accepts and ignores the key, so the achieved state is read back and reported rather than assumed | DD-102, DD-109 |
| `resolvconf-symlink` | probe | ubuntu | `/etc/resolv.conf` is repointed only when it targets the stub; Tailscale takes the file over later | DD-102 |

<!-- OS-DIVERGENCE-INVENTORY:END -->

The Caddy repository line (`any-version`, distribution-agnostic) is deliberately not a divergence.

---

## 10. Verification layers

| Check | Scope | On the workstation |
|---|---|---|
| `bash -n`, `shellcheck -x` | `install.sh`, `common.sh`, `scripts/*`, `kur.sh`, the `.command` files | yes |
| `bats tests` | shell and contract checks | yes, with explicit skips for missing Linux tools |
| Python unit tests, browser suites with the layout audit (**DD-270**) | backends, the download service, interface against fixtures | yes |
| TypeScript build and `kaynak.sha256` | Konsol's sources and the committed build | yes |
| `caddy validate`, `dnsmasq --test` | the rendered files | no: stage 6 runs them on the target with real values (**DD-106**) |
| `systemd-analyze verify`, nft, iptables | units and rules | no: the Linux suites only |
| Live checks on the test host | everything above, installed | no |

A missing validator is reported as not verified, never as a pass. Commands and what each suite covers are
in [`../tests/README.md`](../tests/README.md).
