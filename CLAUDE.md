# CLAUDE.md

Working guide for any AI assistant in this repository. Read this first.

## Project Overview

The project is named **Obhut** (repository `drs0me1/obhut`, **DD-255**); paths, units and
commands on the server keep their earlier `master-stack`/`debian-server-installer` names.
Active code lives under `Data/`; the repository root holds the server bootstrap
`kur.sh` (run on the server: `curl -fsSL https://raw.githubusercontent.com/drs0me1/obhut/main/kur.sh | sudo bash`,
**DD-228**), `wireguard.command` (WireGuard devices over SSH) and `onar.command` (SSH "Denetle ve onar",
**DD-239**), plus the Git-ignored `kurulum/` (the SSH host they and `yedek.command` use, backups `yedek.command` downloads into `kurulum/yedek/`, and downloaded
WireGuard device profiles/QR codes), this file and `README.md`. The repository is public: never commit host
addresses, real domains, credentials or personal paths. Bare paths in this file and in `Data/docs/` (`install.sh`,
`config/defaults.env`, `tests/`, `CHANGELOG.md`, …) are relative to `Data/`.

This is generation 3 of Obhut (`OBHUT_NESIL="3"` in `install.sh`, **DD-295**): a single-purpose download
server on the tailnet. The installer turns a clean Debian 13 (trixie) or Ubuntu 24.04/26.04 LTS host into a
Tailscale exit node with host dnsmasq + Caddy on the tailnet, a persistent firewall and Konsol, the web
console. The built-ins are fixed: Konsol, Tailscale, Caddy, dnsmasq, the firewall, the download service
(qBittorrent: a fixed Quadlet unit that `panel/master_indirme.py` writes, its
image pinned by digest, **DD-295**), Files (server folders, trash, RAR extraction with `unar`, **DD-296**),
folder WebDAV (Paylaşımlar), WireGuard (installed turned off, **DD-272**) and Transmitter, the operator's
tunnel hub, as the system service `master-tunel` (**DD-299**), and the operator's Git server, Gitea, as a
second fixed Quadlet unit that `panel/master_git.py` writes (**DD-301**). There is no application
engine (no Compose or Kubernetes reader, inspector or generator), no internet names or certificates (except the optional public name that tunnel agents and WireGuard devices
dial, **DD-305**), and no
Konsol account: Konsol, the download interface (`indir.<domain>`) and WebDAV are served on the tailnet only,
and Caddy's device check lets only another Tailscale device in. From the internet the server admits SSH,
Tailscale, the tunnel hub's agent port (TCP 443, **DD-299**), the open WireGuard ports and, while the
operator switches it on, the torrent port. There is no
Docker (**DD-152**). Generation 3 installs only on a clean operating system: stage 0 stops on any older
Obhut, generation 2 included (**DD-272**). There is no reconcile / self-healing engine by design.

Authoritative behaviour: [`Data/docs/contract.md`](Data/docs/contract.md).
Architecture: [`Data/docs/architecture.md`](Data/docs/architecture.md).
Non-obvious rationale: [`Data/docs/design-decisions.md`](Data/docs/design-decisions.md)
(`DD-*` entries; one-line index in [`Data/docs/decisions-index.md`](Data/docs/decisions-index.md)).
Konsol's API: [`Data/docs/konsol-api.json`](Data/docs/konsol-api.json), generated from the route table.

**How generation 3 was built (DD-295):** on the branch `nesil-3`; the plan, its decisions (N1–N10), the
phases and their checklists are in [`Data/docs/nesil-3.md`](Data/docs/nesil-3.md). Generation 2's
history is [`Data/docs/rebuild.md`](Data/docs/rebuild.md) (how it was built, **DD-271** to **DD-276** and
**DD-278**) and `main` at 2.2.0; the last 1.x release (1.2.0) is **DD-277**.

Cursor rules for the tree:
`.cursor/rules/master-stack.mdc`.

The installer is destructive: firewall, systemd, network state. Treat every change as production-infrastructure work.

## Language Rules

- **Speak to the user in Turkish.** Conversational replies only.
- **Operator-facing strings are Turkish** (messages printed by
  `install.sh` and helpers). Match existing style in each file.
- **Markdown documentation and commit messages stay in English.**
- **`tests/*.bats` stay English** for comments and `@test` names
  (Turkish `@test` names break `bats` under `tr_TR.UTF-8`).
- Keep each artifact internally consistent.

## Execution Rules

- **The `nrm` host is the operator's live server (2026-12-12).** It carries the
  operator's tunnels (Transmitter's agents moved there) and their Git data. Unless the
  user says otherwise, on `nrm` only: re-run the installer over the existing install
  (`kur.sh`, or `install.sh` from a checkout), `sudo`, mutating `systemctl` and reboots
  without per-turn approval. **Not covered any more:** wipes, a clean reinstall, deleting
  or overwriting the operator's data (the Git data, the tunnel hub's state, shares,
  downloads) and stopping a service for longer than a check needs; ask first. Never print
  the tunnel hub's state (token hashes) or Gitea's `app.ini` (its secret keys). The host
  `nano` holds the stopped originals the Git data and tunnels came from: never delete
  anything there. The installer asks for no accounts, and Konsol has none: scripted checks reach
  the backend through its socket as the local caller (`sudo obhut`).
  Folder shares are managed in Konsol (Dosyalar → Paylaşımlar). Add and
  remove test peers with `master-wg`/`wireguard.command` (never print a
  profile; QR codes of test peers only). Answer the
  re-run questions with their defaults and `E` at the confirmation, and report
  what was used. Other hosts are not covered.
  Non-default config values still need the user.
- **Never open, print or copy `kurulum/kurulum.env`** — it holds the
  operator's SSH host for `wireguard.command` and `onar.command`, not service passwords. Downloaded device
  profiles contain private keys and must also stay
  private. There is no Tailscale auth key any more
  (**DD-147**): the node joins through the login link. Running `wireguard.command`
  with the operator's folder is allowed only when the user asks for it in chat.
- **Relay only the Tailscale login URL** (`https://login.tailscale.com/a/...`)
  and wait; it expires if left unused.
- That authorization does **not** cover: local Mac outside this repo;
  `git reset --hard`, `git push`, force-push, tag deletion, history
  rewrite; other hosts; Tailscale account/ACL changes; publishing repo
  content elsewhere.
- Read-only inspection is always fine.
- **Report what was actually run** and the real outcomes.

## Working Conventions

- Prefer static analysis first (`bash -n`, `shellcheck`, `bats tests`).
  Escalate to live `nrm` installs when static review cannot catch the
  failure mode — still report destructive commands.
- Analyze before editing; check `docs/design-decisions.md` and
  `docs/contract.md` before "fixing" intentional behaviour.
- Wait for approval before making changes unless the user already asked
  for that change.
- Smallest possible change. No opportunistic refactors.
- Show the diff before committing. Commit only when the user asks (unless
  a user rule says otherwise for that turn).
- Keep version history in Git. `kur.sh` installs whatever `main` holds (**DD-228**):
  every push to `main` reaches the next install, so `main` must stay installable.
  There is no exported installer to rebuild.
- Versions (**DD-260**, **DD-292**): `OBHUT_SURUM` in `install.sh` is the semantic version people see
  and rises with every build: a build that only fixes raises the last number (2.1.0 → 2.1.1), one that
  adds or changes behaviour the operator sees or uses raises the middle one (2.1.1 → 2.2.0); the first
  number is `OBHUT_NESIL`. Each version has its section `## [X.Y.Z] — <date>` at the top of
  `CHANGELOG.md` naming its build, and is tagged `vX.Y.Z` when it is pushed; a GitHub release is
  published only when the user asks. `V2_VERSION` stays the build number that servers compare.
- Bump `V2_VERSION` in `install.sh` on every behavioural change to the
  installer tree, and `OBHUT_SURUM` with it, unless the build since the last push already did. Record
  user-facing changes under the version's section in `CHANGELOG.md` and add a `DD-*` entry when
  rationale is non-obvious.
- Preserve idempotency: re-runs against a provisioned host must stay safe.
- Prefer security over convenience when both achieve the same result; flag
  the trade-off.
- Single source of truth for ports/paths/chain names:
  `config/defaults.env`. Do not restate literals elsewhere.
- Do not grow a general-purpose reconcile engine (contract + rules).

## Key Paths

| Path | Purpose |
|------|---------|
| `kur.sh` (root) | Server bootstrap (**DD-228**): downloads the repository archive (`main`, or `KUR_REF=<commit\|tag\|branch>`; `KUR_URL` takes an archive of a tree not on GitHub yet, `https://` or a `file://` path on the server), places the runtime tree in `/root/debian-server-installer` atomically and starts `install.sh` on the terminal. Konsol's "Güncelle" runs it through `master-guncelle`, pinned to a commit and its `V2_VERSION` (`KUR_GUNCELLE`, **DD-233**) |
| `.claude/` (root) | Claude Code's project setup: `settings.json` asks before `git push`, `git reset --hard`, tag deletion and history rewrites, and wires two hooks: `hooks/kurulum-koru.py` refuses a tool call that names `kurulum/` or its `kurulum.env` (also a command line that only mentions it: write such text with the file tools; a recursive search or archive of the repository root from the shell is not seen, so never run one there), `hooks/kabuk-denetle.py` runs `bash -n` and shellcheck on a shell script right after it is edited. Skills: `sinama` (the full local check round of `Data/tests/README.md`) and `nrm-dene` (the working tree on the test host through `kur.sh`, only when the user asks). Agent: `obhut-denetci` (a read-only review of a change against these rules before a commit) |
| `kurulum/kurulum.env` (root) | `SSH_HOST` of `wireguard.command`, `onar.command` and `yedek.command`, Git-ignored, mode 600; template `Data/config/kurulum.env.example` |
| `wireguard.command` (root) | WireGuard device menu over SSH (**DD-124**, **DD-143**): pick a network, list/add/remove/QR, 7) DNS change, 8) regenerate the network after typing `onayla`; it runs the server's `master-wg` and refuses a server whose build differs from the checkout's. The server's backup is `yedek.command`'s (**DD-306**); this menu keeps only explicitly downloaded device profiles and QR codes on the Mac |
| `yedek.command` (root) | The backup over SSH (**DD-306**): 1) runs `obhut yedek` and downloads the file into `kurulum/yedek/` (checked against the server's SHA-256), 2) uploads one and runs `obhut geri-yukle` (clean install only). Streaming needs root or passwordless sudo on the server |
| `onar.command` (root) | "Denetle ve onar" over SSH when Konsol cannot be reached (**DD-239**): runs `master-onar` (or `master-onar --denetle`) on the server |
| `kurulum/wireguard/` (root) | Only what `wireguard.command` downloads on request: device profiles and their QR pictures (**DD-132**), mode 600. The installer never reads this folder and nothing is sent to the server (**DD-143**) |
| `Data/install.sh` | Orchestrator, stages 0–7: gates and the one input (the generation gate `check_generation`, the domain, one confirmation), packages (with Podman, `catatonit`, `wireguard-tools`, `qrencode`, `unar`, `gpg`, `zstd`), Tailscale, addresses and the user area, tools and units, firewall, dnsmasq + Caddy + Konsol + the built-ins and the download service (`master_indirme.py kur`), verification. `V2_VERSION` (build), `OBHUT_SURUM` (release), `OBHUT_NESIL` (generation) |
| `Data/common.sh` | Shared helpers (OS gate, atomic writes, templates, locks, retries) |
| `Data/config/defaults.env` | Ports, paths and chain names of the base, WireGuard's `WG_*` keys, the download service's `INDIRME_*` keys (unit, image tag, state and settings folders, bridge, subnet, web and torrent ports), the container guard's `KONTEYNER_*` keys, the generation gate's `NESIL_FILE` and `ESKI_NESIL_IZLERI`; `VPN_BLOCK_DEST4/6` is the firewall's and the container guard's vocabulary |
| `Data/panel/master_indirme.py` | The download service (**DD-295**): writes `master-indirme.container` and `.network` into `KONTEYNER_BIRIM_DIR` (image pinned by digest in `INDIRME_STATE_DIR/imaj`, `Pull=never`, web interface on `127.0.0.1:INDIRME_WEB_PORT`, `/srv/downloads` through its bind anchor, PUID/PGID of the Files account), seeds qBittorrent's settings once, `kur` (stage 6), the worker actions (`baslat`, `durdur`, `yeniden-baslat`, `torrent-ac`, `torrent-kapat`, `denetle`), `guncelle` (pull, pin, restart; only on the operator's confirmation, **DD-214**), the read model and the log without password lines; the container guard's input row |
| `Data/panel/master_git.py` | The Git server (**DD-301**): writes `master-git.container` and `.network` (image `GIT_IMAGE` pulled once and pinned by digest in `GIT_STATE_DIR/imaj`, `Pull=never`, web interface on `127.0.0.1:GIT_WEB_PORT`, `GIT_DATA_DIR` as Gitea's `/data` owned by `GIT_ACCOUNT`), seeds a locked `app.ini` only where none exists (never shown), `kur` (stage 6), `baslat`/`durdur`/`yeniden-baslat`, the view; the container guard's second row. `templates/git.caddy` and `git-dnsmasq.conf` serve `git.<domain>` |
| `Data/panel/master_container_network.py`, `master_container_binds.py` | The container guard (nft table `KONTEYNER_NFT_TABLE`: egress only to the internet, DD-224; the torrent port's ingress permit; WAN DNAT to any other container dropped, DD-294) and the bind anchor pinned at every start (**DD-226**) |
| `Data/panel/master_settings.py` | The settings transaction (**DD-156**, **DD-265**, **DD-275**): plan → apply → timed confirmation → commit or rollback, in its own systemd unit under the installer's lock, with `master-settings-guard.timer`; sections `dns`, `domain`, `wireguard` (`AyarIstegi`) |
| `Data/scripts/master-wg`, `Data/panel/master_wireguard.py`, `Data/systemd/wg-quick-master-stack.conf` | WireGuard built in (**DD-272**): the server-side tool (installed to `SBIN_DIR` in stage 4; `durdur`/`baslat`, networks wg0…wg9 in `WG_NETWORKS_FILE`, the settings worker's caller mode, **DD-275**), Konsol's typed routes under `/api/konsol/wireguard`, the `wg-quick@` drop-in. The firewall reads the networks file and `WG_STOPPED_FILE` itself |
| `Data/panel/master-panel`, `master_api.py`, `master_olaylar.py` | Konsol's root backend (Python stdlib, root, Unix socket `PANEL_SOCKET` only, **DD-180**). It answers only the route table in `master_api.py` (request and reply shapes; `python3 panel/master_api.py openapi\|ts` generates `docs/konsol-api.json` and `tools/konsol-ui/src/api/sema.ts`) plus `/cihaz-denetle`, the device check Caddy's `forward_auth` asks before every request to `panel.` and `indir.` (204 only for another Tailscale device; there is no account or session, **DD-295**); live events (Server-Sent Events read with fetch, **DD-259**) |
| `Data/scripts/obhut`, `Data/panel/master_obhut.py` | `sudo obhut` (**DD-268**): `durum`, `denetle`, `onar`, `guncelle`, `indirme durum\|baslat\|durdur\|yeniden-baslat\|torrent-ac\|torrent-kapat`, `geri-al`, `genel-ad` (the public name, **DD-305**), `yedek`, `geri-yukle`, `yedek-denetle` (**DD-306**); over Konsol's socket, falling back to systemd's unit states |
| `Data/panel/master_yedek.py` | The backup and its restore (**DD-306**): one gpg-encrypted tar.zst of `config.env`, `ayarlar.json`, `/etc/wireguard`, the hub's `state.json`/`tls/`, Gitea's pin and data (Gitea stopped while read), the shares' registry, qBittorrent's pin and settings in `YEDEK_DIR`; restore only on a clean install with the same local domain (each shared folder made again and the share bound to it), then the installer re-run and a check (`git fsck`, sqlite, LFS, counts). Called by `obhut yedek \| geri-yukle \| yedek-denetle` and by Konsol's Sistem → Yedek (`al` as `YEDEK_UNIT`; the download link is the root backend's one route without `X-Konsol`) |
| `Data/scripts/master-onar`, `Data/panel/master_onar.py` | Check and repair (**DD-239**, **DD-241**): 21 fixed steps that put the installer's own settings back; Konsol's Sistem → Sağlık runs it as `ONARIM_UNIT`, `master-duvar-denetim.timer` runs `--duvar` hourly |
| `Data/scripts/master-guncelle`, `Data/panel/master_update.py` | Konsol's "Güncelle" (**DD-233**): the GitHub check (only builds of the same generation, **DD-272**) and the pinned re-run as `GUNCELLEME_UNIT` |
| `Data/files-panel/master-files-panel` | Built-in Files backend (`master-files-panel`, loopback `FILES_PANEL_PORT`, downloads uid, no password; trash in `.cop`) behind Dosyalar' Sunucu klasörleri and Çöp kutusu; the RAR job (**DD-296**: "Buraya çıkar", `lsar` lists and refuses encrypted, unreadable or oversized archives, `unar` extracts in the background into a hidden `.cikar-` folder under the file size limit, one job at a time, `GET`/`POST /api/extract`). Its unit is rendered straight into `UNIT_DIR` (**DD-272**) |
| Built-in WebDAV (`paylasim`) | **DD-158/192:** `master_shares.py` owns `SHARE_STATE_FILE` (`/etc/master-stack/webdav.json`, 0600 root, scrypt hashes, schema 5); `master_webdav.py` runs as the downloads uid on `127.0.0.1:SHARE_PORT` with a systemd credential (`master-paylasim.service`); `master-share-network.timer` finishes an interrupted change. Each folder's `/s/<id>/` and account have one Tailscale policy, served at `paylas.<domain>` and `TAILSCALE_IPV4:SHARE_PORT`. See contract.md and `Data/docs/folder-shares.md` for limits and recipient ACL requirements |
| `Data/console/` | The editor bundle `duzenleyici.js` (built from `Data/tools/duzenleyici`, **DD-249**), the Ô mark `obhut.svg`/`obhut.png` (**DD-256**) and `yeni/`, Konsol's committed build (with `manifest.json` and `obhut-192.png`/`obhut-512.png`, **DD-268**). The installer places these at the root of `CONSOLE_WEB_DIR` and deletes every other file there (**DD-267**); Caddy serves them at `panel.<domain>` on the tailnet |
| `Data/tools/transmitter/`, `Data/transmitter/`, `Data/systemd/master-tunel.service` | Transmitter (**DD-299**): the Go sources (copied without history; nothing naming a real host goes in), and the programs `sh tools/transmitter/derle.sh` builds from them for linux amd64/arm64 and the agents' darwin arm64 and windows amd64, with `SHA256SUMS` and `kaynak.sha256` (must match `derle.sh --ozet`). Stage 6's `ensure_tunel` places them in `TUNEL_LIB_DIR` and runs the hub on `WAN_IPV4:TUNEL_PORT` (agents) with its management on the root-only Unix socket `TUNEL_SOCKET` (**DD-300**: no panel, password or login of its own); `Data/panel/master_tunel.py` is Konsol's client for it (Bağlantı → Tüneller). Plan: nesil-3.md §8 |
| `Data/tools/konsol-ui/` | Konsol's interface (**DD-258**): Vue 3 + TypeScript + Vite sources (not shipped), built with `npm ci && npm run derle` into `console/yeni/` (the folder keeps its phase name); `console/yeni/kaynak.sha256` must match the sources (`kaynak-ozeti.sh`). Five sections (nesil-3.md 4.2, **DD-298**, **DD-302**): Genel (the first page: what needs attention, the services, the shares, the connections, the server); Servisler (İndirme, Git); Dosyalar (Sunucu klasörleri, Çöp kutusu, Paylaşımlar, Depolama); Bağlantı (Tailscale, WireGuard, Yerel adlar, Genel ad, Tüneller); Sistem (Sağlık, Güncellemeler, Sunucu, Yedek) |
| `Data/scripts/` | `firewall.sh` (installed as `master-firewall`), `refresh-tailnet-config`, `wait-tailnet-addr`, `tailscale-udp-gro`, `master-wg`, `master-onar`, `master-guncelle`, `obhut` |
| `Data/systemd/` | Unit, timer and drop-in templates: the backends (`master-panel`, `master-files-panel`, `master-paylasim`), `master-firewall`, the timers (`master-settings-guard`, `master-share-network`, `refresh-tailnet-config`, `master-duvar-denetim`), `tailscale-udp-gro` and the `wg-quick@` drop-in. The download service's units are not here: `master_indirme.py` writes them |
| `Data/templates/` | `Caddyfile` (the site `panel.<domain>` with the device check, the import folder), `dnsmasq.conf`, `paylasim.caddy`, `paylasim-dnsmasq.conf`, `indirme.caddy` (`indir.<domain>` with the device check), `indirme-dnsmasq.conf` |
| `/etc/wireguard/networks` (host) | WireGuard's network registry, written by `master-wg net-add/net-remove`, read by `master-firewall`, `refresh-tailnet-config`, the installer's check and Konsol (**DD-136**) |
| `Data/tests/` | Bats, Python unittest, Playwright, layout audit, Linux namespace and live suites; `panel-harness.py` runs the backend with a test's values (never installed). See `Data/tests/README.md` |
| `Data/docs/contract.md` | What the installer and Obhut do and refuse |
| `Data/docs/architecture.md` | Layout and data flow |
| `Data/docs/design-decisions.md` | `DD-*` rationale |
| `Data/docs/decisions-index.md` | One line per `DD-*` entry with its status and file |
| `Data/docs/nesil-3.md` | How generation 3 was planned and built (**DD-295**) |
| `Data/docs/rebuild.md` | How generation 2 was built (**DD-271**) |
| `Data/docs/archive/` | Historical documents and retired `DD-*` entries (`design-decisions-retired.md`), older `CHANGELOG.md`/session history; not current behaviour |

## Constraints

- Root-only, single-host. The only input is the local domain, asked on the
  server terminal (**DD-228**); the installer needs a TTY and one confirmation. No unattended mode,
  except Konsol's "Güncelle" re-run of an existing install (**DD-233**: pinned commit, Tailscale-only start).
- Clean installs only (**DD-271** K1 and S3, **DD-272**): stage 0 stops before any write when `STATE_DIR`
  exists without `NESIL_FILE` holding `OBHUT_NESIL`, or when a path in `ESKI_NESIL_IZLERI` exists. No
  migration code, no option accepted and ignored, no redirect for old addresses; Konsol's update check
  offers only builds of the same generation. A removed feature leaves no file, unit, route, setting key,
  test or text behind (rebuild.md ground rule 2, nesil-3.md ground rules).
- Debian 13 (trixie), Ubuntu 24.04 (noble) or Ubuntu 26.04 (resolute)
  only (**DD-102**). Generation 2 was live-verified on Debian 13 (DD-272 to DD-276); generation 3's live
  check is nesil-3.md phase 5.
- The built-ins are fixed: Konsol, Tailscale (exit node), Caddy, dnsmasq, the firewall, the download
  service, the Git server, Files, folder WebDAV, WireGuard and the tunnel hub. WireGuard is installed turned off: the installer creates no
  network; Konsol's Bağlantı → WireGuard (or `master-wg net-add`) creates them, and WireGuard devices reach only
  the internet (**DD-177**). Podman runs the download service and the Git server only (**DD-208**: no daemon, API socket or
  auto-update timer); there is no Docker.
- The download service and the Git server (Gitea, **DD-301**: `panel/master_git.py`, `GIT_*`, `git.<domain>`,
  Konsol's Servisler → Git, the hub's built-in target `obhut` reaches only its port) are the two containers the
  shipped tree names. The download service (qBittorrent,
  **DD-295**); there is no application engine and no way to add another container. Its unit is fixed:
  image pinned by digest (`Pull=never`) and updated only on the operator's confirmation (**DD-214**), its
  own bridge whose egress reaches only the internet (**DD-224**), the web interface on `127.0.0.1` behind
  Caddy's device check, `/srv/downloads` through its bind anchor as the Files account (**DD-226**,
  **DD-227**), no privileged mode, devices or host namespaces, and its log never shown with a line that
  names a password (**DD-251**). Its only WAN publication is the torrent port, closed after install and
  opened or closed in İndirme at once (no timed confirmation); the container guard lets in exactly that
  DNAT and drops WAN connections DNAT'd to any other container (**DD-294**).
- Tailnet only, except the tunnel hub's agent port (**DD-299**): there are no internet names, certificates, public sites or WAN sharing, except the optional public name agents and WireGuard devices dial (`obhut genel-ad`, **DD-305**). Konsol, the
  download interface and WebDAV are served on the Tailscale address; Konsol has no account, and Caddy's
  device check admits only another Tailscale device. The firewall is fixed (no operator rules). The
  settings plan covers DNS, the local domain and WireGuard's actions: WireGuard's openings wait for the
  60 s confirmation from Tailscale and roll back unconfirmed, closings and DNS commit at once, the local
  domain waits 300 s.
- DD-192: each folder has one connection policy (enabled, RO/RW, expiry); new shares are on, RO, seven
  days, and RW requires an explicit acknowledgement. The registry is schema 5 only: another schema or a key
  this version does not write fails closed. Partial saves preserve omitted fields under locks. Share edits
  restart active WebDAV and interrupt transfers. Authentication and attempt/connection budgets remain
  mandatory. See `Data/docs/folder-shares.md` for limits.
- No upstream other than a `127.0.0.1` port or Konsol's socket, no automatic DNS writes. The one tunnel is the tunnel hub (**DD-299**), managed through its own socket.
- The security floor (rebuild.md ground rule 7, kept by nesil-3.md): the root backend on a Unix socket
  behind Caddy's `forward_auth`, answering only its route table and `/cihaz-denetle`; the CSP (no inline
  code, no `eval`, nothing from elsewhere); the tailnet first; typed words for irreversible actions; plan →
  apply with a timed confirmation for anything that can cut the operator off; repair (`master-onar`). The
  Konsol backends themselves stay private (socket/loopback). No switch, environment value or hidden option
  exists only for tests in a shipped file (ground rule 3; tests use `tests/panel-harness.py`).
- Request and reply shapes live in the route table (`panel/master_api.py`); `docs/konsol-api.json` and
  `tools/konsol-ui/src/api/sema.ts` are generated from it, and the committed build must match its sources.
- Do not delete or recreate other software's iptables chains (Tailscale's
  `ts-*`); manage only the project chains (`CHAIN_*`) and the container guard's nft table. Netavark owns
  the containers' DNAT/SNAT.
