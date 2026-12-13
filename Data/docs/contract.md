# Behaviour Contract

**Status:** the authoritative statement of what Obhut (generation 3) does and what it deliberately
refuses: the installer, the base, the download service, access, Konsol, and the health, repair and update
paths. It is implemented by `install.sh` and the helpers it installs. Where the code and this document
disagree, the code wins and this file is corrected.

Companion documents: [architecture.md](architecture.md) (where each part lives and how data moves),
[folder-shares.md](folder-shares.md) (folder WebDAV's protocol and limits),
[design-decisions.md](design-decisions.md) (why; one line per entry in
[decisions-index.md](decisions-index.md)), [konsol-api.json](konsol-api.json) (Konsol's routes, generated
from `panel/master_api.py`), [nesil-3.md](nesil-3.md) (how generation 3 was planned and built). History is
in [../CHANGELOG.md](../CHANGELOG.md), [rebuild.md](rebuild.md) (generation 2) and [archive/](archive/).

Bare paths are relative to `Data/`. A key in capitals (`SHARE_PORT`, `INDIRME_WEB_PORT`) is declared once
in `config/defaults.env` and written into `state.env`; a value given beside it here is an illustration,
the file is the source.

## Contents

1. [What Obhut is](#1-what-obhut-is)
2. [The installer](#2-the-installer)
3. [The base](#3-the-base)
4. [The download service](#4-the-download-service)
5. [Access](#5-access)
6. [Konsol](#6-konsol)
7. [Health, repair, update and recovery](#7-health-repair-update-and-recovery)
8. [systemd lifecycle](#8-systemd-lifecycle)
9. [What Obhut refuses](#9-what-obhut-refuses)
10. [Manual Tailscale admin steps](#10-manual-tailscale-admin-steps)
11. [Success criteria](#11-success-criteria)

---

## 1. What Obhut is

- **One host, root only, one purpose.** Obhut turns a fresh Debian 13 or Ubuntu 24.04/26.04 LTS server
  into a download server on the tailnet: a Tailscale exit node with local names, Caddy on the tailnet, a
  persistent firewall, qBittorrent in a container, the downloads shared over WebDAV, and a web console,
  Konsol (**DD-255**: the project's name; paths and units keep their `master-stack` names).
- **Built-ins:** Konsol, Tailscale, Caddy, dnsmasq, the firewall (project chains and the container guard),
  the download service (qBittorrent, **DD-295**), the Git server (Gitea, **DD-301**), Files (server folders,
  trash, RAR extraction, **DD-296**), folder WebDAV (Paylaşımlar), WireGuard (installed and off) and the tunnel
  hub. Podman runs the download service and the Git server (**DD-208**); there is no Docker (**DD-152**).
- **There is no application engine** (**DD-295**): no Compose or Kubernetes reader, no generator, no
  application records and no way to add another container from Konsol. The download service is a fixed
  unit that `panel/master_indirme.py` writes.
- **The tailnet only.** Konsol, the download service's interface and WebDAV are served on the Tailscale
  address; there are no internet names, certificates or public sites. The one exception is an optional public
  name the operator points at the server, which tunnel agents and WireGuard devices dial instead of the WAN
  address (**DD-305**); nothing is served under it. From the internet the server admits
  SSH, Tailscale's UDP port, the open WireGuard networks' ports and, while the operator switches it on,
  the torrent port (§5.1).
- **No account.** Konsol has no user, password or session: every panel request must come from another
  Tailscale device (§6.3), and the tailnet's policy decides who that is.
- **Generation 3 installs only on a clean operating system** (**DD-271**, **DD-272**, **DD-295**). A host
  that carries an older Obhut (generation 1 or 2) stops at stage 0. There is no migration, no
  compatibility option and no redirect for old addresses.
- **There is no reconcile engine** (§9). Nothing runs unasked except the bounded timers listed in §8.

The security floor, which every change must keep:

- Konsol's root backend listens only on a Unix socket behind Caddy's device check (`forward_auth`);
  nothing serves it on TCP (**DD-180**).
- The interface carries a strict CSP: no inline code, no `eval`, nothing loaded from elsewhere.
- The tailnet comes first: every change that can cut the operator off is planned, applied and confirmed
  from Tailscale within a deadline, else rolled back (§5.2).
- Irreversible actions need a typed word.
- The container may open connections to the internet only, never to the tailnet, private ranges or the
  host itself (**DD-224**, **DD-229**).
- Passwords are never written in plain text, never logged and never sent to the browser after they are
  set.

---

## 2. The installer

### 2.1 Starting it (DD-228)

The operator runs, on the server:

```bash
curl -fsSL https://raw.githubusercontent.com/drs0me1/obhut/main/kur.sh | sudo bash
```

`kur.sh` (repository root):

- needs root, `curl`, `tar` and `sha256sum`, and an interactive terminal (`ssh -t`) unless it runs as an
  update (§2.6);
- downloads the repository archive of `KUR_REF` (default `main`; a commit or tag) from GitHub, or
  `KUR_URL` (an archive of a tree not yet on GitHub, `https://` or a `file://` path on the server), and
  prints its SHA-256;
- unpacks it without owners and without `__pycache__`, and copies only the runtime tree (`install.sh`,
  `common.sh`, `config`, `templates`, `scripts`, `systemd`, `panel`, `files-panel`, `console`) to
  `/root/debian-server-installer` through an incoming folder and a swap; a failed swap puts the previous
  copy back. Documents and tests never reach the server;
- checks `install.sh` with `bash -n`, and refuses while `RUNTIME_DIR/install.lock` is held (an install, a
  Konsol settings worker or a share change is running);
- starts `install.sh` with the terminal as standard input.

`install.sh` runs itself again under `systemd-inhibit --what=shutdown:sleep --mode=block`, so a shutdown
cannot land in the middle of a stage; without `systemd-inhibit` it does not start.

### 2.2 Gates (stage 0, before any configuration is written)

In this order:

1. Root.
2. A supported system (**DD-102**): `ID`, `VERSION_CODENAME` and the major `VERSION_ID` of `os-release`
   together are Debian 13 (trixie), Ubuntu 24.04 (noble) or Ubuntu 26.04 (resolute); anything else stops.
3. **The generation gate** (**DD-272**): when `STATE_DIR` exists, `NESIL_FILE` must be a regular file
   holding exactly the installer's `OBHUT_NESIL` (`3`), and no path of `ESKI_NESIL_IZLERI` (the 1.x store
   engine and registries) may exist. Otherwise: "Bu sunucuda eski nesil bir Obhut var …; bu sürüm yalnız
   temiz bir işletim sistemine kurulur". A generation 2 host stops here.
4. The architecture is recorded; anything but `amd64` warns (arm64 is not live-verified).
5. The recorded OS identity in `state.env` is compared with the live one (**DD-104**); a change re-applies
   the OS-dependent steps even when files are byte-identical. A missing record is not a change.
6. `iptables`/`ip6tables`, when present, must use the nft backend tailscaled uses (**DD-108**); stage 1
   makes the check mandatory once the package is installed.
7. An interactive terminal (not in update mode).
8. An active ufw stops the run: two owners of `INPUT` are refused.
9. `RUNTIME_DIR/install.lock` within `LOCK_WAIT_SECONDS`.
10. A pending Konsol settings change (`SETTINGS_PENDING_FILE`) stops the run until it is confirmed,
    rolled back or discarded.
11. `SERVER_ROOT` must be an absolute path under `/srv` (**DD-144**); system directories are refused.
12. In update mode a first install (no saved domain) and a host whose Tailscale is not logged in are
    refused.

The generation marker and `config.env` are written only after the operator's confirmation, so a cancelled
run leaves no configuration behind ("kurulum iptal edildi; hiçbir ayar değiştirilmedi"); only the log
folder and the runtime folder exist.

### 2.3 What it asks

- **Only the local domain, on a first install.** One DNS label, `[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?`, with
  no default; the question repeats until the answer is valid. The name becomes `panel.<domain>`,
  `indir.<domain>` and `paylas.<domain>`. A later run takes, in this order, the name confirmed in Konsol
  (`SETTINGS_FILE` `domain`, **DD-157**) or the previous run's (`config.env`) and asks nothing.
- Then one summary (no password in it) and one confirmation, `E/h` with `h` as the default.
- **No account, password, key or Tailscale auth key** comes from installer input (**DD-147**): the node
  joins Tailscale through the login link stage 2 prints, and folder accounts are created in Dosyalar →
  Paylaşımlar. Konsol has no account.
- In update mode there is no question: the confirmation was given in Konsol.

### 2.4 Stages

| Stage | Work |
|---|---|
| 0 | The gates and the domain above; the confirmation; `NESIL_FILE`; `config.env` (`LOCAL_DOMAIN`, `TIMEZONE`, and `GENEL_AD` when set) |
| 1 | Restart managers suspended for apt (`NEEDRESTART_SUSPEND=1`, **DD-103**); `apt-get update` that tolerates an unreachable Caddy repository on a host that has Caddy (**DD-253**); `full-upgrade` on every run; the base packages (`ca-certificates curl ethtool iproute2 procps kmod iptables nftables coreutils util-linux diffutils jq dnsutils unattended-upgrades python3 gpg gpg-agent zstd`, **DD-153**, the last three for the backup, **DD-306**); the nft check, now mandatory; `podman netavark aardvark-dns catatonit`, `wireguard-tools qrencode` and `unar` (**DD-296**) without recommends; `podman info`; the timezone; unattended-upgrades (§3.1) |
| 2 | Tailscale's repository (suite from `os-release`, its `Release` probed first, **DD-106**), the UDP buffer floor and BBR before the package (**DD-18**, **DD-111**), the package, forwarding sysctls, the UDP GRO unit, the login with its 410 recovery, the exit-node and SSH preferences, online within `TS_ONLINE_DEADLINE_SECONDS` (§3.2) |
| 3 | WAN and Tailscale addresses detected and `state.env` written; the user area's folders created and its ownership repaired (§3.3) |
| 4 | The backend modules and tools into `SBIN_DIR` (`master_indirme.py`, the container guard and bind helpers among them); the settings guard and share timers; WireGuard's tool, `wg-quick@` drop-in, kernel module and `WG_CONF_DIR`; the firewall, address refresh and hourly firewall check units; the settings guard timer enabled |
| 5 | `master-firewall` enabled and applied when its inputs changed or it is not active (with the container guard); the address refresh and hourly firewall timers enabled |
| 6 | dnsmasq and Caddy installed masked when missing; dnsmasq's files (the base's, WebDAV's and the download service's) rendered, filtered by Konsol's DNS choices and validated (`dnsmasq --test`); systemd-resolved's stub handled (§3.4); the Caddyfile and the WebDAV and download sites rendered, Konsol's files placed (§6.1), `caddy validate` with the real Tailscale address; the drop-ins; each service restarted only when needed; Konsol's root backend, the Files backend and folder WebDAV (registry prepared first); then the download service (`master_indirme.py kur`, §4.2) |
| 7 | The built-ins proven (Files on loopback, WebDAV's 401 as the Files account, `paylas.<domain>` and `TAILSCALE_IPV4:SHARE_PORT`; the download service's interface on its loopback port without a sign-in and `indir.<domain>` behind the device check, its name in DNS); the share timer enabled; WireGuard's open networks started unless WireGuard is stopped; `master-firewall --check`; `podman info`; the settings guard enabled; forwarding read back (fatal), buffer floor, BBR and the update policy read back (warnings); DNS of every name in `SERVICE_NAMES` at `127.0.0.1` and the Tailscale address; out-of-domain `REFUSED`; WireGuard's networks; Konsol's gates (§11) |
| — | The summary and the manual Tailscale steps (§10) |

Addresses are detected once, in stage 3, into `state.env`; every later stage reads them there.

### 2.5 Re-runs (idempotency)

- A re-run is the same program: `full-upgrade`, one confirmation, the domain kept.
- Every managed file is written through a temporary file and an atomic rename with an explicit mode
  (`atomic_write`); a symlinked target is refused. Templates use `__NAME__` tokens; a token left unfilled
  is fatal. With unchanged inputs a re-run changes no byte of a generated file and restarts only a service
  whose files changed, that is not active or whose configuration is newer than its last start; an OS
  change restarts the edge services once.
- What survives a re-run: `config.env` choices, `SETTINGS_FILE`, the WebDAV registry (IDs, hashes, the
  connection policies), WireGuard's networks, keys, device profiles and stopped marker, and the download
  service's pinned image, torrent switch and qBittorrent's own settings (`INDIRME_CONFIG_DIR`). The
  installer never pulls the image again once one is pinned; an image update is the operator's action in
  Konsol (§4.5).
- Stage 7 starts every open WireGuard network (its `wg-quick@` unit enabled) unless WireGuard is stopped as
  a whole (`WG_STOPPED_FILE`); a network closed on its own stays closed across a re-run and Konsol's update.
- The installer owns only its own files (**DD-96**): it does not hunt for earlier units, users, packages
  or data, and never runs a global `apt purge` or `userdel`.

### 2.6 The update path (DD-233, DD-260, DD-292)

- **Offer.** Konsol's backend reads the tip commit of `GUNCELLEME_DAL` on `GUNCELLEME_REPO` (the GitHub
  API) and that commit's `Data/install.sh`: `V2_VERSION`, `OBHUT_SURUM` and `OBHUT_NESIL` (a file without
  it is generation 1). A build is offered only when its generation equals `state.env`'s `OBHUT_NESIL` and
  its build number (`v2-<n>`) is higher; another generation is reported as needing a clean installation.
  The answer is cached six hours, a failed check is retried after 15 minutes, a manual check runs at most
  once a minute. `OBHUT_SURUM` is the version people see and rises with every build (**DD-292**); only
  the build number decides. A newer build that carries the installed version is named with its build.
- **Start.** Sistem → Güncellemeler or `sudo obhut guncelle`, only from a Tailscale device or the socket's
  local caller, only for the commit and version shown, never while an update runs or a settings change is
  pending. The backend starts `master-guncelle uygula <commit> <version>` as the transient unit
  `GUNCELLEME_UNIT`; it fetches that commit's `kur.sh`, which accepts only a 40-hex commit and refuses a
  downloaded `V2_VERSION` other than the confirmed one, and runs the installer with `V2_GUNCELLEME=1`.
- **Result.** `GUNCELLEME_DURUM_FILE` (key=value) and `GUNCELLEME_LOG_FILE` (0600); Konsol shows the stage
  and, on failure, the last meaningful line. There is no automatic update and no rollback: the previous
  code is in Git.
- The download service's image is not part of this path; it has its own check and confirmation (§4.5).

### 2.7 Fail-closed behaviour

A failure must never leave the host more exposed than before the run.

| Failure | Behaviour |
|---|---|
| Any stage aborts | Non-zero exit naming the stage, the line and the log path (`LOG_DIR`) |
| Caddy's repository unreachable on a host that has Caddy | Stage 1 goes on, Caddy is not upgraded this run, a warning names the cause; any other failing repository, or a host without Caddy, stops (**DD-253**) |
| A network step | Bounded retries with wall-clock budgets; the last attempt's code is reported (**DD-24**, **DD-55**) |
| Firewall apply fails partway | The staging chain is discarded and the active policy stays; a cold boot with an unreadable registry gets a narrow rescue guard (SSH, Tailscale transport, established, loopback, IPv6 control) and `--check` keeps failing, so Caddy, WireGuard and the download service stay down |
| `ip6tables` missing while IPv6 forwarding is on | Hard failure, never an IPv4-only policy (**DD-45**) |
| dnsmasq or Caddy installed but not yet configured | The unit stays masked, so no open resolver on `0.0.0.0:53` and no default site |
| Stage 6 aborts | dnsmasq and/or Caddy stay masked (off); a re-run is the recovery |
| A rendered dnsmasq or Caddy configuration does not validate | Stop with the tool's line and directive before any restart (**DD-106**) |
| Tailscale never comes online | Stop before anything is published |
| WebDAV registry preparation fails | Stop before the service starts; systemd refuses the unit without its credential |
| The download service's image cannot be pulled or pinned | "İndirme servisi kurulamadı"; nothing is pinned, the unit is not written; a re-run tries again |
| A file cannot be written with its owner and mode | Hard failure; the temporary file is removed |

Nothing is repaired silently and nothing is retried forever: every wait has a deadline and says which.

---

## 3. The base

### 3.1 System and packages

- Only what the base uses is installed (**DD-153**); the installer's own `.deb` downloads are not kept
  (`APT::Keep-Downloaded-Packages=false`, **DD-125**).
- `unattended-upgrades` follows the distribution's own origins (Debian stable and security, Ubuntu
  security) plus the Tailscale and Caddy repositories, runs daily at `APT_UPGRADE_TIME` (04:00) plus up to
  30 minutes, and never reboots by itself (**DD-113**, **DD-184**).
- sysctl drop-ins sort last (`99-zz-…`, **DD-105**): IPv4/IPv6 forwarding (read back in stage 7, fatal),
  a UDP socket buffer floor of `NET_BUF_FLOOR_BYTES` that never lowers a higher value (**DD-18**), and
  BBR with `fq` when `tcp_bbr` loads (**DD-111**; otherwise the default stays and a warning is logged).
- The timezone is `TIMEZONE`.

### 3.2 Tailscale

- The official repository and package. The node always joins through the login link; the operator
  approves it in a browser (**DD-147**).
- `tailscale up --advertise-exit-node --ssh` with three bounded attempts; a dead auth path (HTTP 410) is
  classified from the LocalAPI, never from the journal, and the daemon is restarted without its
  dependants between attempts (**DD-37**, **DD-42**). Then `tailscale set --advertise-exit-node
  --ssh=true --stateful-filtering=true --netfilter-mode=on --snat-subnet-routes=true` holds the
  preferences (**DD-43**, **DD-74**).
- UDP GRO forwarding is set once per boot on the default-route interfaces (`tailscale-udp-gro`,
  **DD-11**).
- The Tailscale IPv4 and IPv6 are written to `state.env`; IPv4 is mandatory.
- Who may use the exit node, and who may administer the server, is the tailnet policy's decision: grant
  `autogroup:internet`, not broad private access. The installer edits no ACL or grant.

### 3.3 The user area

- `SERVER_ROOT` is `/srv` (**DD-144**). The installer creates, when absent, `downloads`
  (`DOWNLOADS_PATH`, where qBittorrent saves), `media`, `media/movies`, `media/series` and the trash
  `.cop` (`FILES_PANEL_TRASH`), all opened through pinned descriptors (**DD-187**).
- On every run the tree's owner and mode are repaired selectively: only directories and single-link
  regular files whose owner differs from `DOWNLOADS_UID:DOWNLOADS_GID` or whose mode differs from
  0775/0664 change; nothing is followed through a symlink and links and special files are skipped
  (**DD-84**, **DD-187**).
- The Files account: systemd needs a user entry for `DOWNLOADS_UID`. An existing name for the uid and gid
  is used, otherwise the system account and group `DOWNLOADS_ACCOUNT` (no login, no home) is created.
  Ownership on disk stays numeric. The download service writes as the same uid and gid (§4.1).
- `PRIVATE_STATE_ROOT` (`/var/lib`) holds the server's private state (Tailscale, Podman, qBittorrent's
  settings) and is invisible to the Files account's services (**DD-225**).

### 3.4 Local names (dnsmasq)

- dnsmasq listens on `lo` and `tailscale0` only, with `bind-dynamic`; no DHCP, `no-resolv`, `no-hosts`,
  `local=/<domain>/`, `local-ttl=60` (**DD-60**).
- Names point at the current Tailscale IPv4 through `interface-name=<name>,tailscale0/4`; the address is
  never written into a dnsmasq file, so a changed address needs nothing regenerated.
  - `panel.<domain>`: the base's file `DNSMASQ_CONF_FILE` (`SERVICE_NAMES` is `panel`);
  - `paylas.<domain>`: WebDAV's `modul-paylasim.conf`;
  - `indir.<domain>`: the download service's `modul-indirme.conf`;
  - the operator's records and forwarding: `SETTINGS_DNS_FILE` (a Tailscale target or a fixed IPv4/IPv6
    address; up to 100 records; up to four public upstream servers).
- A query outside the local domain is `REFUSED` unless forwarding is switched on; a local name the server
  does not answer (unknown, or a record switched off) never goes upstream.
- Bağlantı → Yerel adlar edits the operator's records (each can be switched off) and forwarding; DNS-only
  changes commit at once (**DD-163**). The managed names (`panel`, `paylas`, `indir`) are listed read-only
  with their owner (`GET /api/konsol/adlar`) and cannot be taken by a record. The settings' `dns` object
  holds only `records`, `forward` and `servers`; any other key is refused.
- Where systemd-resolved is active (Ubuntu), `DNSStubListener=no` is written and its effect read back, and
  `/etc/resolv.conf` is pointed from the stub to resolved's uplink file (**DD-102**, **DD-109**).

### 3.5 Caddy

- Caddy binds the Tailscale IPv4 by default (`{$TAILSCALE_IPV4}` from `state.env` through the drop-in's
  `EnvironmentFile=`) and serves plain HTTP on `CADDY_HTTP_PORT` (80) inside the tailnet, whose transport
  Tailscale encrypts. Its admin API is the Unix socket `CADDY_ADMIN_SOCKET` in a folder only Caddy can
  open; TCP 2019 is closed and `systemctl reload caddy` uses the socket (**DD-180**).
- The base Caddyfile holds the site `http://panel.<domain>` (§6.1) and `import CADDY_MODULES_DIR/*.caddy`.
  That folder holds two files, both rendered by the installer: `paylasim.caddy` (WebDAV, §3.9) and
  `indirme.caddy` (`http://indir.<domain>`: Caddy's device check, then `127.0.0.1:INDIRME_WEB_PORT`).
- Every upstream is `127.0.0.1` or Konsol's Unix socket; there is no other host, no internet site, no
  certificate and no automatic DNS write. The one tunnel is Transmitter's hub (§3.12, **DD-299**), which is
  not behind Caddy.
- Proxy messages are logged at ERROR and above only, so a client closing a stream is not a warning
  (**DD-193**).

### 3.6 The host firewall

`master-firewall` (`scripts/firewall.sh`) owns `CHAIN_INPUT` (`MASTER-INPUT`), `CHAIN_SETTINGS`
(`MASTER-SETTINGS`), `CHAIN_FORWARD` (`MASTER-FORWARD`) and `CHAIN_NAT` (`MASTER-NAT`) in both families
(**DD-59**), and applies the container guard (§3.7). The policy is fixed: there are no operator rules.
Nothing is persisted to disk (**DD-17**): `master-firewall.service` applies the policy at boot and
whenever tailscaled restarts (`PartOf=`).

**`MASTER-SETTINGS`**, at position 1 of `INPUT` (before tailscaled's `ts-input`, whose blanket accept would
otherwise bypass a deny; **DD-156**, **DD-172**):

1. every open WireGuard network's interface dropped (host ingress from a VPN client, before anything
   else);
2. loopback and established/related return;
3. the tailnet allowlist (return), from `master_settings.py tailnet-ports`: SSH (IPv4 and IPv6), Caddy
   HTTP (IPv4), DNS TCP/UDP (IPv4 and IPv6), `SHARE_PORT` (IPv4) and Tailscale's own PeerAPI ports read
   from its status; then each open WireGuard network's UDP port and ICMP/ICMPv6;
4. every other new tailnet connection to the host dropped (**DD-172**, **DD-173**).

**`MASTER-INPUT`**, right behind `ts-input` (re-added when tailscaled lost its jump):

1. open WireGuard interfaces dropped; loopback; established/related; everything arriving on `tailscale0`
   (the allowlist above already decided);
2. IPv4: DNS (TCP/UDP 53) from a container bridge (`KONTEYNER_BRIDGE_PREFIX+`) to that bridge's own
   address, for Aardvark (**DD-229**);
3. IPv6: the NDP, PMTU and echo ICMPv6 types;
4. new WAN connections only to Tailscale's UDP port, host SSH (`SSH_PUBLIC_PORT`) and, IPv4 only, the
   tunnel hub's `TUNEL_PORT` (TCP, **DD-299**) and each open WireGuard network's UDP port;
5. one WAN drop, then an unconditional drop.

The torrent port is not in these chains: it reaches the container through Podman's DNAT and the container
guard's permit (§3.7, §4.4).

**WireGuard forwarding** (only for open networks while WireGuard is not stopped, **DD-177**; a network is
open while its `wg-quick@` unit is enabled, the one state `master-wg net ac|kapat`, `net-add` and
`baslat|durdur` write): `MASTER-FORWARD` drops every `VPN_BLOCK_DEST4`/`VPN_BLOCK_DEST6` destination from
each `wgN` (private, CGNAT, loopback, link-local, multicast, reserved, NAT64), accepts `wgN` → WAN, drops
any other `wgN` ingress, and lets only established replies from the WAN back in. `MASTER-NAT` masquerades
each subnet out of the WAN. With no active network both chains and their jumps are absent, not empty
(**DD-175**). wg-quick carries no `PostUp`: every rule is `master-firewall`'s.

Rules of the firewall:

- Each chain is built in a staging chain (`CHAIN_STAGING_PREFIX`) and swapped in, so the host never runs a
  partial policy; leftover staging chains are removed at the end of a good apply (**DD-1**, **DD-95**).
- The WAN interface is the live default route at apply time; a renamed NIC warns and still gets a policy
  (**DD-94**).
- Third-party rules in `INPUT`, `FORWARD` and `POSTROUTING` are never deleted; tailscaled's `ts-*` chains
  are never flushed; only one jump per project chain is inserted.
- The WireGuard registry is validated first (interface `wg0`–`wg9`, scope `inet`, ports, subnets, no
  symlink, no duplicate), closed networks included; a malformed line changes no rule. Only open networks
  get rules.
- `master-firewall --check` verifies shape and count, not presence: exactly one jump per parent, the WAN
  drop after every WAN allow with no unconditional accept before it, the exact number of WAN allows, the
  exact rule count of each chain, the allowlist in order with `MASTER-SETTINGS` first in `INPUT`, no
  staging leftover, the absence of WireGuard chains without networks, and the container guard (**DD-94**,
  **DD-95**). Caddy and every `wg-quick@` network start only after it passes
  (`ExecStartPre=+master-firewall --check`, **DD-180**); the download service checks the guard itself
  (§3.7).
- A measured window of about 850 ms at boot between a usable WAN address and the policy is accepted; only
  sshd, which the policy allows anyway, listened then (**DD-95**).

### 3.7 The container guard

One nftables table, `inet KONTEYNER_NFT_TABLE`, with a forward and an input chain at priority −10, so an
accept in Netavark's or Tailscale's chains cannot bypass its drops (**DD-211**, **DD-224**, **DD-229**).
Netavark keeps its own NAT; no foreign table is touched. Its one input is the download service
(`master_indirme.guard_row`: the bridge `INDIRME_BRIDGE` and its publications).

- **Input (the host closed to the container):** traffic from a bridge to any host address is dropped,
  except replies to connections the host opened and DNS (TCP/UDP 53) to the bridge's own gateway address.
- **Forward, in order:**
  1. a connection in on the WAN interface that was DNAT'd to anything but a `KONTEYNER_BRIDGE_PREFIX`
     bridge is dropped (**DD-294**): a container Obhut did not install cannot open a port to the
     internet by publishing it. A missing WAN interface fails the guard closed;
  2. traffic that neither enters nor leaves a bridge passes (exit node, WireGuard);
  3. replies to container-originated connections pass;
  4. a new connection out of a bridge is dropped over IPv6, toward `tailscale0` and toward any
     `VPN_BLOCK_DEST4` range, so the container reaches the internet only; other traffic not entering a
     bridge passes, as does traffic within the bridge;
  5. **ingress:** the open torrent port is let in only as the DNAT Podman made for it: into the download
     service's bridge, from the WAN interface, IPv4, TCP or UDP, exactly that original address and host
     port, to that container port (**DD-217**'s rule). A permit is written only while the address is the
     host's now (read from the interfaces). The web interface on `127.0.0.1` needs no permit: the host
     reaches it through its output path;
  6. everything else into a bridge is dropped.
- A bridge name outside `KONTEYNER_BRIDGE_PREFIX`, a publication other than TCP on `127.0.0.1` or a port
  on an IPv4 address, or a value of `state.env` it cannot read fails the whole guard closed: the old rules
  stay.
- **Writers and readers:** `master-firewall` applies it (a torrent switch runs `master-firewall`). Delete
  and rebuild are one nft transaction, followed by an exact comparison. The download service's unit only
  checks it (`--check`) in `ExecStartPre` and is retried until it is in place (**DD-223**).

### 3.8 Files

**The file backend** (`files-panel/master-files-panel`, `master-files-panel.service`, **DD-139**,
**DD-159**) serves Dosyalar' Sunucu klasörleri, Çöp kutusu and Depolama's folder list for `SERVER_ROOT`.

- It runs as the Files account, never as root, and listens only on `127.0.0.1:FILES_PANEL_PORT`; Caddy
  routes Konsol's `/api/*` (other than `/api/konsol/*`) to it after the device check. Unit: no
  capabilities, `ProtectSystem=strict` with only `SERVER_ROOT` writable, `PRIVATE_STATE_ROOT`
  inaccessible, `PrivateTmp`, `PrivateDevices`, `ProtectHome`, `NoNewPrivileges`, network to and from
  loopback only, `@system-service`, `ProtectProc=invisible`, `PrivateIPC`, `MemoryDenyWriteExecute`,
  `MemoryMax=1536M` with `OOMPolicy=continue` (the archive tool shares it), 64 tasks, one CPU.
- It keeps its own gates: the Host `panel.<domain>`, `X-Konsol: 1` and a same-origin fetch on `/api/*`
  (a download, opened as a link, needs no header and is still refused cross-site), CSP and `no-store`.
- Paths never leave the root: each step is opened from a directory descriptor with `O_NOFOLLOW`, a symlink
  is listed but never followed, `..` and `/` in a name are refused. Names over 255 bytes, with `/` or
  (when new) with control characters or outer spaces are refused.
- Nothing overwrites: rename and move use `renameat2(RENAME_NOREPLACE)` and refuse an existing target; a
  folder cannot move into itself; the root's `.cop` is never a move or trash source.
- Upload: `POST /api/upload?path=&name=` with the file as the body, up to 64 GiB, streamed to a temporary
  name, synced and renamed into place (an existing name is 409); refused before the body (507) and stopped
  while streaming when free space would fall under min(5 GiB, 10 % of the file system) (**DD-145**,
  **DD-180**).
- Delete moves the item into `SERVER_ROOT/.cop/<id>/` with an origin record on the same disk. Restore puts
  it back (into the root when its folder is gone; a taken name gets a number). Permanent delete works only
  from the trash; it and emptying the trash need the typed word in the interface. The trash is reachable
  through no other path and hidden in the root listing.
- Text: the first 1 MiB of a regular file; NUL in the first 8 KiB is binary; the encoding is guessed
  (UTF-8, else Windows-1254; `.nfo` as CP437) or chosen. **The editor** (**DD-249**): a file the backend
  calls editable (read whole, decodable without loss, one hard link, no setuid/setgid, owned by the
  account) is saved only while its SHA-256 version is unchanged (409) and the encoded text fits 1 MiB
  (413), in the same encoding and line endings; a missing character is refused. The save is the one
  exception to "nothing overwrites": a temporary file with the old owner, mode and extended attributes,
  the old file checked again, then a rename.
- Folder rows carry their item count and walked size (a walk budget; no size when empty or unwalked,
  **DD-247**).
- **RAR extraction** (**DD-296**, "Buraya çıkar"): only a regular `.rar` file (a multi-part set from its
  first part). Before anything is written `lsar -j` lists it: a password-protected, unreadable, empty or
  over-20,000-entry archive is refused (422), as is one whose total size would leave less than the upload
  reserve free (507). Then `unar` extracts it as a background job into a hidden staging folder
  (`.cikar-<hex>`) beside the archive, with the file size limited to the free space (`RLIMIT_FSIZE`), six
  hours at most, one job at a time (409 for a second); links and special files are dropped, modes become
  0775/0664, and the one resulting item is renamed into the folder under a free name (`name (2)`, …). The
  page asks for the job's state (`GET /api/extract`); a staging folder left by a restart mid-job stays
  visible for the operator to delete. Each start is an audit line (`dosya: … arsiv-cikar`).

### 3.9 Folder WebDAV

Folders are shared over WebDAV by the built-in `master-paylasim.service` (`panel/master_webdav.py`,
**DD-158**, **DD-159**, **DD-192**), managed in Dosyalar → Paylaşımlar. The binding rules, limits and
tests are in [folder-shares.md](folder-shares.md); the contract in short:

- Each share is one folder under the user area with its own stable 24-hex ID, `/s/<id>/` path, user name
  and password (scrypt hash; 8–256 characters, **DD-168**), and one connection policy `{enabled,
  permission ro|rw, expires}`. A new share starts on, read-only, for seven days; writable access needs the
  acknowledgement `ack_write`. At most 32 non-overlapping shares; the root, hidden folders and the trash
  are never shared.
- `SHARE_STATE_FILE` is a 0600 root registry of schema 5; any other schema, or a key this version does not
  write, fails closed ("Paylaşım kaydı desteklenmiyor"). The service reads it as a systemd credential
  (`LoadCredential`); no password enters argv, environment, logs or browser storage.
- The service runs as the Files account on `127.0.0.1:SHARE_PORT` only. Caddy publishes it on the tailnet
  as `paylas.<domain>` and `TAILSCALE_IPV4:SHARE_PORT` (**DD-98**, for clients that do not resolve the
  local names), passing the client address as `X-Share-Client-IP`. There is no internet side.
- Every share change takes `install.lock` and `paylasim.lock`, is refused while a settings change is
  pending, restarts an active WebDAV service (interrupting all transfers) and waits for its 401; a
  failure restores the previous registry. `master-share-network.timer` (every 30 s) only finishes a change
  a crash interrupted.

### 3.10 WireGuard (built in, off)

- **Installed with the base, off** (**DD-271** K6, **DD-272**): stage 1 installs `wireguard-tools` and
  `qrencode`, stage 4 installs `master-wg` into `SBIN_DIR`, the `wg-quick@` drop-in, the kernel module
  (and `WG_MODULES_LOAD_FILE`) and an empty `WG_CONF_DIR` (0700). No network is created; the first one
  is created in Konsol's Bağlantı → WireGuard (**DD-291**).
- **The server is the source of truth** (**DD-124**, **DD-143**): `WG_CONF_DIR/wgN.conf` (0600) holds a
  network's key and one `# peer: <name>` block per device; device profiles live in `WG_CLIENTS_DIR-wgN/`
  (0600 in 0700); `WG_NETWORKS_FILE` holds one tab-separated line per network (interface, UDP port, the
  fixed scope `inet`, server and subnet IPv4 and IPv6, default DNS, name). Nothing is read from or sent to
  the operator's workstation.
- **Networks** `wg0`…`wg9` (`WG_NETWORKS_MAX`): `wgN` is `WG_ADDR_BASE4.N.0/24` and
  `WG_ADDR_BASE6::N:0/112` (server `.1`/`::N:1`; a device's IPv6 ends in the hex of its IPv4 host number,
  **DD-135**), MTU `WG_MTU`. A new network's UDP port is 1024–65535 and may not be a base port (SSH,
  Tailscale, DNS, Caddy HTTP, `FILES_PANEL_PORT`, `SHARE_PORT`) or another network's; the interface
  suggests `WG_PORT_DEFAULT` for the first network and the first free port from `WG_PORT_NEXT` for later
  ones (the state's `defaults.port`). Adding one writes the files, enables the unit, applies the
  firewall, then starts the network; a failing step removes every trace.
- **Internet only** (**DD-177**): a device reaches the internet through WAN masquerading and nothing on
  this server or behind it (§3.6); there is no WireGuard listener of any service.
- **Peers** through `master-wg` only (same validation, the installer's lock, live apply): add (keys made on
  the server, the next free address, the profile stored), remove, DNS (only the profile's line,
  **DD-130**), keepalive, a peer switched off (its block commented out, so it stays off across reboots,
  **DD-140**), profile and QR (PNG only to a non-terminal, **DD-132**). Changes reach a running interface
  with `wg syncconf`; `wg-quick@wgN` restarts only when needed (**DD-123**). A device is "Bağlı" while its
  received bytes grew within 45 s and its handshake is under three minutes old; a sampler reads every
  network every 10 s (**DD-137**). The endpoint is the public name when one is set (**DD-305**), else
  `WAN_IPV4` (**DD-138**).
- **Through the settings plan** (**DD-275**, §5.2): starting WireGuard as a whole, adding a network and
  opening one wait for the 60 s confirmation; stopping it (`master-wg durdur`: the open networks listed in
  `WG_STOPPED_FILE`, their units disabled, the firewall drops their ports, forwarding and NAT,
  **DD-229**), closing and removing a network commit at once; regenerating a network's key commits at once
  after the typed word, as does removal. A network's DNS and name and every peer action stay immediate.
  Only the networks file and the stopped marker enter the pending change, never a key or a profile.
  While a settings change is pending, `master-wg` refuses every verb that changes WireGuard's state or
  those files (`net-add`, `net-remove`, `net ac|kapat`, `net-settings`, `reset`, `durdur`, `baslat`)
  outside the worker's caller mode; the peer verbs stay open (they touch only a network's peer blocks and
  device profiles, which no plan restores). A network closed on its own keeps its registry line, keys and
  profiles but no UDP port, forwarding or NAT: opening or closing it applies the firewall again; stopping
  WireGuard as a whole removes every port.
- `wireguard.command` (repository root, macOS) drives the same tool over SSH for the operator; it refuses
  a server whose `master-wg version` differs from the repository's build.

### 3.11 Podman

- `podman`, `netavark`, `aardvark-dns` and `catatonit` without recommends; `podman info` must work in
  stages 1 and 7 (**DD-208**). No API socket is enabled, no site forwards one, and the auto-update timer
  stays off. Podman runs two containers, the download service and the Git server (§3.13).
- The download service's Quadlet files live in `KONTEYNER_BIRIM_DIR`; systemd's generator turns them into
  `master-indirme.service` at each `daemon-reload`. Images and layers live in
  `/var/lib/containers/storage`.

### 3.12 The tunnel hub (Transmitter)

- Transmitter (**DD-299**, **DD-300**) is the operator's tunnel: one Go program that is the hub here and an agent on
  each other machine. Agents dial out to the hub and every tunnel runs inside that one connection. Its
  sources are `tools/transmitter/`; `transmitter/` holds the programs built from them (linux amd64/arm64 for
  the server, darwin arm64 and windows amd64 for agents), `SHA256SUMS` and the sources' digest.
- Stage 6 checks `SHA256SUMS`, places the programs in `TUNEL_LIB_DIR` and runs `master-tunel.service`:
  `DynamicUser`, `CAP_NET_BIND_SERVICE` only, state in `/var/lib/master-tunel`, restarted when a program or
  the unit changed. Stage 7 needs a 404 from the agents' listener and the status from the socket.
- The hub listens on `WAN_IPV4:TUNEL_PORT` for agents (its own self-signed certificate, which an agent pins),
  answering only the agent connection, the install scripts and the agent programs. Management is the
  Unix socket `TUNEL_SOCKET` (0600 in the unit's 0700 runtime folder, no login: only root opens it). The hub
  has no web panel, password, ACME, move to another server or Docker install command; it runs no local agent,
  and it does not look up its public address. No tunnel listens on this server; the one address on it a
  tunnel may reach is the Git server's (`TRANSMITTER_SERVER_TARGETS`, the built-in target `obhut`,
  which the hub dials itself and no machine may be named; **DD-301**).
- Konsol's Bağlantı → Tüneller is its interface (`/api/konsol/tunel`): machines (state, last contact, listening
  services, a scan, a port probe, a display name, new install commands, removal with the typed word, which
  takes the machine's tunnels with it) and tunnels (add, edit, switch, remove). A machine's install commands
  carry a one-time code valid for 15 minutes; its token never reaches the browser.
- The unit carries `WAN_IPV4`; a changed address needs a re-run.
- **The public name (DD-305).** `sudo obhut genel-ad <name>` accepts a DNS name only when its A record is
  `WAN_IPV4`, writes it as `GENEL_AD` into `config.env` (the installer keeps it on a re-run), restarts the hub
  and gives the stored WireGuard device profiles the name as their endpoint host (`master-wg endpoint`);
  `--kaldir` removes it. The unit reads `config.env` as an `EnvironmentFile`: with a name, new agents' install
  commands and environment use `wss://<name>:TUNEL_PORT`, and every agent that connects receives the name and
  then `wss://WAN_IPV4:TUNEL_PORT`, each with the hub's fingerprint, as its fallback addresses (agents keep the
  latest list in `hubs.json`, replaced on every connection, so the IP follows the server). The certificate names no public host,
  so the pin is what an agent checks. A server rebuilt elsewhere with the hub's `tls/` and state needs only the
  name's DNS record changed. Konsol's Bağlantı → Genel ad shows the name, its A record's addresses and `WAN_IPV4`,
  and sets or removes it with the same rules after asking (`GET`/`POST /api/konsol/genel-ad`).

### 3.13 The Git server (Gitea)

- Gitea (**DD-301**) is the base's second container: `panel/master_git.py` writes `master-git.container` and
  `.network` (`GIT_*`). Its image is the release tag `GIT_IMAGE`, pulled once and pinned by digest in
  `GIT_STATE_DIR/imaj` with the tag it came from (`Pull=never`); a build that names another tag pulls it on
  its run. There is no image update in Konsol.
- Its bridge `GIT_BRIDGE` (`GIT_SUBNET`) is under the container guard like the download service's (egress to
  the internet only). It publishes its web interface on `127.0.0.1:GIT_WEB_PORT` only; Caddy serves it as
  `git.<domain>` behind Konsol's device check with no body limit, and the tunnel hub may dial it (§3.12).
  Gitea's own accounts and sign-in apply on top. Gitea's SSH is off.
- `GIT_DATA_DIR` is Gitea's `/data`, owned by the system account `GIT_ACCOUNT` (stage 6 creates it), whose uid
  the image's `git` user takes. A server without `gitea/conf/app.ini` gets a locked one (install page off,
  self-registration off, sign-in required to see anything, SQLite); Obhut never rewrites an existing one (the
  image's start writes the unit's `GITEA__` setting into it), and Konsol never shows it. The first account on a new server is made with `gitea admin user create` in the
  container. Stage 7 needs Gitea's health answer on its port, 403 from `git.<domain>` for the server itself
  and the name answering with the Tailscale address.
- Konsol's Servisler → Git reads its state, version and repository count and starts, stops or restarts it
  (`/api/konsol/git`); repair and health include `master-git.service`.

---

## 4. The download service

qBittorrent is the download service (**DD-295**), installed in stage 6 and managed in Konsol's
Servisler → İndirme and with `sudo obhut indirme`. `panel/master_indirme.py` is its only writer; the backend
reads its state and starts the tool as a worker for every change.

### 4.1 The unit

`master_indirme.py` writes two Quadlet files into `KONTEYNER_BIRIM_DIR` and runs `daemon-reload` only when
one changed:

- `INDIRME_UNIT.network`: a bridge network named `INDIRME_UNIT` with the subnet `INDIRME_SUBNET` and the
  interface `INDIRME_BRIDGE` (a `KONTEYNER_BRIDGE_PREFIX` name, so the container guard covers it).
- `INDIRME_UNIT.container`:
  - the image as pinned in `INDIRME_STATE_DIR/imaj` (`<repository>@sha256:…`) with `Pull=never`, the
    container name `INDIRME_UNIT`, the journal as its log driver, `NET_BIND_SERVICE`, `SETFCAP` and
    `SYS_CHROOT` dropped;
  - `PUID`/`PGID` = `DOWNLOADS_UID`/`DOWNLOADS_GID` (it writes as the Files account, **DD-227**),
    `WEBUI_PORT=8080`, `TORRENTING_PORT=INDIRME_TORRENT_PORT`;
  - the web interface published on `127.0.0.1:INDIRME_WEB_PORT` only; while the torrent switch is on,
    `WAN_IPV4:INDIRME_TORRENT_PORT` over TCP and UDP as well (§4.4);
  - `INDIRME_CONFIG_DIR` at `/config` and `DOWNLOADS_PATH` at `/downloads` through its bind anchor
    (**DD-226**: pinned again at every start by `master_container_binds.py bagla`, released by `birak`);
  - `Restart=always` after 10 s, 180 s to start, 25 s to stop (`--stop-timeout=10`);
  - `ExecStartPre` checks the container guard (**DD-223**), then pins the bind anchor;
  - `Wants`/`After` `network-online.target` and `master-firewall.service` (no `Requires=`),
    `RequiresMountsFor` the downloads folder, `WantedBy=multi-user.target`.

### 4.2 Install and first start

`master_indirme.py kur` (stage 6, safe to repeat): creates `INDIRME_STATE_DIR` (0700) and
`INDIRME_CONFIG_DIR` (0750, owned by the Files account); seeds qBittorrent's `qBittorrent.conf` only when
there is none (save path `/downloads`, the torrent port, the legal notice accepted, port forwarding off,
the web interface without a sign-in for `INDIRME_SUBNET`, so Caddy's requests through the bridge pass);
pulls `INDIRME_IMAGE` (a tag) and pins its digest only when nothing is pinned; writes the units and
(re)starts the service when they changed or it is not active. An existing `qBittorrent.conf` is the
operator's and never rewritten.

### 4.3 Actions

`POST /api/konsol/indirme/eylem` and `sudo obhut indirme`: `baslat`, `durdur`, `yeniden-baslat`,
`torrent-ac`, `torrent-kapat`. Each runs as a transient worker unit (`systemd-run`, 300 s) and is an
audit line. `durdur` is `systemctl stop`: the unit stays enabled, so a reboot or "Denetle ve onar" starts
it again, and Sağlık reports it while it is stopped.

### 4.4 The torrent port

Closed after install. `torrent-ac` creates the marker `INDIRME_STATE_DIR/torrent-acik`, applies the
firewall (the guard then permits the publication), rewrites the unit and restarts the service;
`torrent-kapat` does the reverse. A failing step puts the marker and the guard back. The switch commits
at once: it is not a settings plan and has no timed confirmation. The port is published on
`state.env`'s `WAN_IPV4`; when that address is not the host's any more the guard writes no permit and the
port stays closed until the installer runs again (§5.3).

### 4.5 Image updates (DD-214)

- **Check** (`GET /api/konsol/indirme/imaj`, a worker): the pinned image's `RepoDigests` against the
  manifest of `INDIRME_IMAGE` for this host's platform (`podman manifest inspect`, no layer downloaded):
  `guncel`, `yeni` or `denetlenemedi` with the reason. Nothing checks on its own.
- **Update** (`POST /api/konsol/indirme/imaj`, only on the operator's confirmation): the transient unit
  `INDIRME_UNIT-guncelle.service` (40 minutes at most; a second one is 409) pulls the tag, pins the new
  digest, rewrites the unit, restarts the service and removes the previous image; when the digest did not
  change nothing restarts. Its result is `INDIRME_STATE_DIR/guncelleme.json`, shown in Servisler → İndirme.

### 4.6 What Konsol reads

`GET /api/konsol/indirme`: the address `http://indir.<domain>`, the unit's state, the pinned image, the
channel, the torrent switch and port, the last update's result and whether an update runs.
`GET /api/konsol/indirme/gunluk`: the unit's journal, the newest 400 lines, without any line that names a
password (`password|parola`; qBittorrent prints a temporary one on a first start, **DD-251**). The
interface itself is qBittorrent's own, opened at `http://indir.<domain>`.

---

## 5. Access

### 5.1 Exposure classes

Nothing listens on `0.0.0.0` except what the table says; a port number appears once, in
`config/defaults.env`.

| Class | What | Where |
|---|---|---|
| WAN (new connections) | Host SSH `SSH_PUBLIC_PORT` (TCP) | `MASTER-INPUT` |
| | Tailscale `TAILSCALE_UDP_PORT` | `MASTER-INPUT` |
| | The tunnel hub `TUNEL_PORT` (IPv4, TCP; Transmitter's agents, **DD-299**) | `MASTER-INPUT` |
| | Each open WireGuard network's UDP port (IPv4), while WireGuard is not stopped | `MASTER-INPUT` |
| | The torrent port `INDIRME_TORRENT_PORT` (IPv4, TCP and UDP), while switched on in Servisler → İndirme | the container guard's ingress permit |
| Tailnet (`tailscale0`) | Caddy HTTP 80 (IPv4): `panel.`, `indir.`, `paylas.` | allowlist |
| | Caddy on `TAILSCALE_IPV4:SHARE_PORT` (WebDAV for clients without names, **DD-98**) | allowlist |
| | dnsmasq 53 (TCP/UDP), SSH, PeerAPI, WireGuard UDP | allowlist |
| Loopback | File backend `127.0.0.1:FILES_PANEL_PORT` | — |
| | WebDAV `127.0.0.1:SHARE_PORT` | — |
| | qBittorrent's interface `127.0.0.1:INDIRME_WEB_PORT` | — |
| Unix sockets | Konsol's root backend `PANEL_SOCKET` (0660 root:`CADDY_GROUP`), Caddy's admin `CADDY_ADMIN_SOCKET`, the tunnel hub's management `TUNEL_SOCKET` (0600) | — |

IPv6 on the WAN admits only SSH, Tailscale's UDP port and ICMPv6 control; Caddy and WebDAV bind IPv4 only.
WireGuard devices reach no host service at all. There is no NAT discovery, provider port forwarding (the
seeded qBittorrent settings switch its UPnP off) or automatic public DNS write.

### 5.2 The settings transaction (DD-156, DD-265, DD-275)

Every change that can cut the operator off goes through one transaction (`panel/master_settings.py`), run
as an independent worker unit with JSON on standard input under `install.lock`, `settings.lock` and
`state.lock`.

- **Sections** (`AyarIstegi`, a closed shape): `dns` (the operator's records and forwarding), `domain`
  (the local domain) and `wireguard` (one WireGuard action). The request carries the settings revision (a
  hash over `SETTINGS_FILE`, `state.env`, the DNS and Caddy files, the Files unit and WireGuard's networks
  file and stopped marker); a stale one is 409.
- **Plan:** `POST /api/konsol/ayarlar/plan` runs apply's own checks on a copy (no lock, file, timer or
  service touched) and returns what changes before and after, what restarts, warnings, the confirmation
  window and whether it is applicable (a typed word missing).
- **Apply:** the guard timer starts, the pending file (`SETTINGS_PENDING_FILE`, root-only) with snapshots
  of every file the change may touch is durable before the first write, then the sections apply:
  WireGuard through `master-wg`'s caller mode (it inherits the held `install.lock` descriptor and the
  pending change's id, accepted only while that change is applied or rolled back), the domain, DNS. The
  applying deadline is 180 s; a failure rolls back at once.
- **Confirmation windows (decision 1 of DD-275):**

  | Change | Window |
  |---|---|
  | WireGuard started, a network added or opened | 60 s |
  | The local domain | 300 s, confirmed through the new name `panel.<new domain>` |
  | DNS records and forwarding; WireGuard stopped, a network closed or removed, a key regenerated | commits at once |

  An unconfirmed close never reopens. Removing a network and regenerating a key also need the typed word.
- **Confirm** (`ayarlar/onayla`) only from a Tailscale address, within the window, in the same boot; a
  domain change only through its new name. The local caller cannot confirm.
- **Rollback:** `ayarlar/geri-al` or the guard. `master-settings-guard.timer` runs every 2 s only while a
  change is pending (an idle run stops it under the locks; it runs once 15 s after boot, **DD-181**); a
  deadline passed, a reboot or a crash during apply rolls back from the snapshots in reverse. A failing
  rollback is retried after 15, 30, 60 and 120 s; after the fifth failure it is `stuck` (**DD-182**) and
  Konsol offers "Yeniden dene" and "Bırak" (the typed word; files stay as they are, a re-run applies the
  saved settings). The commit marker keeps a durable commit from being undone after a crash.
- **While a change is pending** the installer and share changes are refused, and so is a reboot while one
  is being applied.
- `SETTINGS_FILE` keeps the confirmed DNS choices and local domain across re-runs; WireGuard's state lives
  in its files.
- **The local domain** (**DD-157**) is renamed as structured tokens only in the dnsmasq files (the base's
  and every `modul-*.conf`), the Caddyfile and every file in `CADDY_MODULES_DIR`, the Files unit's
  `--domain` and `state.env`; the Files backend and dnsmasq restart and Caddy reloads. The operator adds
  the new name to Tailscale's DNS settings first; no alias of the old name remains.

### 5.3 Address changes

| Consumer | On a Tailscale address change |
|---|---|
| dnsmasq | nothing: `interface-name` and `bind-dynamic` follow the interface |
| Caddy | restarted by `refresh-tailnet-config` after `state.env` is updated |
| WebDAV, the Files backend, the download service's interface | nothing: loopback and sockets |
| The firewall | nothing: it matches `tailscale0`; the watchdog re-applies a changed PeerAPI port |

A WAN address change is not tracked live. The torrent port is published on the `WAN_IPV4` that
`state.env` holds; the guard writes no permit for an address the host no longer has, so the port stays
closed until a re-run records the new address and the operator switches it on again or restarts the
service. WireGuard profiles carry the endpoint they were made with (**DD-138**).

---

## 6. Konsol

### 6.1 Where it is served (DD-140, DD-267, DD-268)

- `http://panel.<domain>` on the tailnet only. Caddy asks the root backend's device check before every
  request (§6.3), then serves the page files from `CONSOLE_WEB_DIR`, routes `/api/konsol/*` to the root
  backend's socket and any other `/api/*` to the file backend.
- The page files are the committed build of `tools/konsol-ui` (Vue 3 + TypeScript + Vite; nothing is
  built on the server) kept in `console/yeni/`, placed at the root of `CONSOLE_WEB_DIR` beside the editor
  bundle (`duzenleyici.js`) and the marks (`obhut.svg`, `obhut.png`). Only web file types and no hidden
  files are placed; every other file there is deleted; a `CONSOLE_WEB_DIR` outside
  `/usr/local/share/master-stack/` and a build file that would overwrite one of the console files are
  refused. `console/yeni/kaynak.sha256` ties the build to its sources.
- Headers: CSP `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob:;
  connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`
  (no font: Konsol uses the device's own type faces, **DD-297**), `Cache-Control: no-cache`, `nosniff`, `X-Frame-Options: DENY`, no referrer.
  Pages and API replies are compressed (zstd, gzip) except the event stream (**DD-181**).
- The app manifest (`manifest.json` with two icons) makes Konsol installable; there is no service worker.

### 6.2 Sections

Five sections (nesil-3.md 4.2, DD-298, DD-302); `/` and any other address open Genel (`#/indirme` and `#/git` too):

| Section | Contents |
|---|---|
| Genel | The health checks that need attention (shown only when one does), each with a link to its tab; four figure tiles (CPU, memory, disk, uptime); a card for the download service, the Git server and the shares, whose head leads to its tab; Tailscale, WireGuard and the tunnels as rows leading to their tabs; the server's facts (DD-303). It reads only and runs nothing |
| Servisler | Two tabs (DD-302), each in two columns with restart and stop in a "⋯" menu (DD-303). İndirme: the download service: its state and actions, its address, its use while it runs (CPU as a share of the server, memory, network speed and totals, read from the unit's cgroup and the service's bridge), the torrent switch, the image and its update, its log (§4). Git: the Git server: its state and actions, its address ("Gitea'yı aç"), its version and repository count, who reaches it and its pinned image (§3.13) |
| Dosyalar | Sunucu klasörleri, Çöp kutusu, Paylaşımlar, Depolama (§3.8, §3.9) |
| Bağlantı | Tailscale (with the exit node's approval, also a health check that warns until the admin console approves it), WireGuard (§3.10), Yerel adlar (§3.4), Genel ad (§3.12, DD-305), Tüneller (§3.12) |
| Sistem | Sağlık with "Denetle ve onar", Güncellemeler, Sunucu with "Yeniden başlat" (§7), Yedek: take and download a backup (§7.6) |

A timed change shows as a banner with its countdown and Onayla/Geri al. The interface loads no script of
anyone else's, inserts names as text only and never stores a password in the browser.

### 6.3 The device check (DD-147, DD-180)

There is no account, sign-in page or session. Caddy asks the root backend (`GET /cihaz-denetle`) before
every request to `panel.<domain>` and `indir.<domain>`, pages, files and API alike, with the client's
address in `X-Forwarded-For` (a client's own value is overwritten).

- **Another Tailscale device** (100.64.0.0/10 or fd7a:115c:a1e0::/48 and not one of the server's own
  addresses) gets 204 and passes. Tailscale's ACLs decide which devices administer the server.
- **Anything else through Caddy**, the server's own addresses included (a program on the server opening
  Caddy's tailnet address), gets 403 "Konsol yalnız başka bir Tailscale cihazından kullanılır".
- **The local caller** (the socket without Caddy's header: root or Caddy's group, e.g. `sudo obhut`, the
  installer's checks) is trusted.

### 6.4 Backend gates (DD-180)

Both backends refuse a Host other than `panel.<domain>` (DNS rebinding) and require `X-Konsol: 1` and a
same-origin `Sec-Fetch-Site` on `/api/*` (CSRF); the root backend lets one read through without `X-Konsol`,
the backup's download link (`GET /api/konsol/yedek/dosya/{name}`), and only with `Sec-Fetch-Site: same-origin`
(DD-306). The root backend also refuses a path with empty, `.` or
`..` segments, accepts only GET, HEAD and POST, checks each connecting process's credentials on its socket
(root or Caddy's group), reads a body only up to 64 KiB within 30 s, and answers with `no-store`, its own
CSP, `nosniff`, `DENY` and no referrer. Caddy opens at most 16 connections to the socket.

### 6.5 The route table (DD-259)

The root backend answers only the routes of `panel/master_api.py`'s table, plus `/cihaz-denetle`; a
request body without its route's shape is 400, a path parameter without its shape matches nothing. The
OpenAPI description [konsol-api.json](konsol-api.json) and the interface's TypeScript types
(`tools/konsol-ui/src/api/sema.ts`) are generated from the table; a committed copy that differs fails the
tests. By area:

| Area | Routes (under `/api/konsol/`) |
|---|---|
| Live state | `kaynaklar`, `saglik`, `etkinlik`, `bekleyen`, `olaylar` (§6.6) |
| İndirme | `indirme`, `POST indirme/eylem`, `indirme/imaj` (GET check, POST update, 202), `indirme/gunluk` (text) |
| Settings and names | `adlar`, `POST ayarlar/plan`, `ayarlar/uygula`, `ayarlar/onayla`, `ayarlar/geri-al`, `ayarlar/birak` |
| WireGuard | `wireguard/state`; per network `nets/{iface}/ayarlar`, `nets/{iface}/peers`; per device `…/peers/{name}/remove`, `dns`, `keepalive`, `durum`, `profile` (download), `qr.png` |
| Files | `paylasim`, `POST paylasim/kaydet`, `paylasim/kaldir`, `depolama` |
| System | `guncelleme` (GET, POST), `onarim` (GET, POST), `onarim/gunluk` (text), `yeniden-baslat` |

The file backend's own routes are GET `/api/state`, `list`, `trash`, `text`, `extract`, `download` and
POST `/api/upload`, `extract`, `mkdir`, `rename`, `move`, `trash`, `trash/restore`, `trash/purge`,
`trash/empty`, `text/save`.

Writes that take long return 202; a stale revision is 409. A device's profile and QR code carry its
private key and are given only on an explicit request, with an audit line that never holds the content;
listings never carry keys.

### 6.6 Live events

`GET /api/konsol/olaylar` is a Server-Sent Events stream read with `fetch` (so `X-Konsol` stays): topics
`kaynaklar` (the host's resources and facts), `saglik`, `islemler` (a running or just finished update or
repair, kept 120 s), `bekleyen` (the pending settings change) and `kapat`; only changed topics are sent, a
heartbeat every 15 s, a stream ends after about 10 minutes and the page reconnects; at most four streams
at once, then 503. One producer serves every stream.

### 6.7 Audit lines

Each backend writes one journal line per write: `panel: konsol <client> <action> <detail> -> ok|hata`
and `dosya: …`. Kinds include `ayar-<action>`, `paylasim-<action>`, `indirme`, `wireguard-<verb>`,
`guncelleme`, `onarim`, `yeniden-baslat` and the file actions. No line holds a password or a key. Konsol
has no page that lists them; `journalctl -u master-panel -u master-files-panel` does.

---

## 7. Health, repair, update and recovery

### 7.1 Sağlık (DD-182, DD-189)

`GET /api/konsol/saglik` (cached 30 s) reports and never repairs: the required units (the core and the
timers, the download service, plus each registered WireGuard network unless WireGuard is stopped or the
network was switched off), Tailscale (running, online, key expiry within 14 days), `master-firewall
--check`, a pending reboot (the flag, else the boot links' kernel against the running one), clock sync,
free space and inodes of the system disk and the user area against the upload reserve, and a pending or
stuck settings change. An unknown probe is a warning, never green.

### 7.2 Denetle ve onar (`master-onar`, DD-239, DD-241)

On request only: from Konsol (Sistem → Sağlık, as `ONARIM_UNIT`), over SSH (`sudo master-onar`,
`sudo obhut onar`, `onar.command` on the Mac) or `--denetle` to change nothing. One run at a time, never
beside an update. Its 21 fixed steps put back what the installer set up and never write new
configuration:

- **Repairs:** the firewall (`--check`, re-apply), forwarding and buffer sysctls, Tailscale (start, the
  exit-node and SSH flags; a login is never forced), the Tailscale address (hands over to
  `refresh-tailnet-config`), the installer's timers, the base services, the download service and the
  WireGuard networks that are meant to run, SSH, the clock sync, DNS (`panel.<domain>`), Konsol and the
  Files backend on the side that does not answer, the modes of its private records, disk space below the
  upload reserve (apt's cache and the journal to 200 MB, never the trash or user files), `dpkg --configure
  -a` when apt is idle.
- **Reports only:** a changed WAN address, an invalid Caddyfile, Podman or the container guard's table
  missing, WireGuard peers that never connected, a read-only root, OOM kills, a pending reboot, a
  half-finished update or settings change, other failed units.

Every step reports `ok`, `onarildi`, `sorun`, `hata` or `atlandi`; the report is `ONARIM_DURUM_FILE`, the
lines go to the journal as `master-onar` and Sistem → Sağlık shows them with `refresh-tailnet-config`'s.

### 7.3 Bounded watchdogs

- `refresh-tailnet-config` (after boot, nightly between 03:00 and 04:00, on Caddy's `OnFailure` and from
  `master-onar`; **DD-61**, **DD-87**, **DD-240**): re-applies a failed or broken firewall, reopens failed
  enabled WireGuard networks once the check passes (**DD-180**), waits for Tailscale, updates
  `TAILSCALE_IPV4/6` in `state.env` and restarts Caddy on a change, and recovers a failed Caddy (resetting
  its start limit).
- `master-duvar-denetim.timer` (hourly): `master-onar --duvar`, the firewall step only.
- `master-share-network.timer` (every 30 s): finishes a share change a crash interrupted; it waits while
  the installer or a settings change holds the locks.
- `master-settings-guard.timer`: the rollback of an unconfirmed settings change (§5.2).

Nothing else restarts services, reverts files or checks drift. The download service's own
`Restart=always` is systemd's.

### 7.4 `sudo obhut` (DD-268)

The server's state and recovery over SSH, as root, through Konsol's socket as the local caller:
`durum [--json]` (version, health, the download service, the pending change; when the backend does not
answer, the core units from systemd and a pointer to `obhut onar`), `denetle` and `onar` (`master-onar`),
`guncelle [--evet]` (only a newer build of the same generation), `indirme durum | baslat | durdur |
yeniden-baslat | torrent-ac | torrent-kapat` (§4.3), `geri-al` (rolls back a pending change) and
`genel-ad [AD | --kaldir]` (the public name, §3.12), and the backup (§7.6): `yedek`, `geri-yukle DOSYA`,
`yedek-denetle`.

### 7.5 Reboot (DD-246)

Sistem → Sunucu → "Yeniden başlat" (a typed word in the interface) is refused while an update or a repair
runs or a settings change is being applied (one waiting for its confirmation is rolled back after the
boot); a transient timer runs `systemctl reboot` 5 s later and the page reloads once the server answers.


### 7.6 Backup and restore (`obhut yedek`, DD-306)

- `sudo obhut yedek` asks a passphrase (at least 12 characters, twice, on the terminal) and writes
  `YEDEK_DIR/obhut-yedek-<date>-<release>.tar.zst.gpg` (0600 in a 0700 root folder; the newest `YEDEK_TUT`
  stay). It holds `config.env`, `ayarlar.json`, `WG_CONF_DIR`, the tunnel hub's `state.json` and `tls/`, Gitea's
  image pin and `GIT_DATA_DIR` without `gitea/tmp`, `gitea/log` and `gitea/sessions` (Gitea's accounts and tokens
  with it), the folder shares' registry, the download service's pin and qBittorrent's settings (not its torrents,
  logs or GeoIP file), with a `manifest.json`.
  It refuses while a settings change is pending or the installer's lock is held, and when one of those parts
  is missing. Gitea is stopped while its data is read and started again however the backup ends; a failed
  start is an error.
- Not in it: Tailscale's identity, `state.env`, downloads, qBittorrent's torrents.
- `sudo obhut geri-yukle DOSYA` runs on a clean install of the same generation with the same local domain and
  refuses a server with a repository, an agent, a WireGuard network or a folder share, a backup of a newer build or a newer
  Gitea, and a wrong passphrase. After the operator confirms the manifest it stops Gitea, the hub, the download
  service and WebDAV, places the files (the Git data owned by `GIT_ACCOUNT`, the hub's files by its unit's user,
  qBittorrent's by the downloads account), makes each shared folder that is missing (empty) and binds the share to
  it, enables the WireGuard networks
  that were open, re-runs the installer and runs the check. It then names the manual steps: the Tailscale
  exit-node approval and tailnet DNS server, and the public name's A record.
- Konsol's Sistem → Yedek takes a backup (the passphrase twice; the root backend hands it to `master_yedek.py al`,
  run as `YEDEK_UNIT`, in a 0600 file under `RUNTIME_DIR` that the worker reads and removes first) and lists the
  backups with their size and the SHA-256 written beside each (`NAME.sha256`). "İndir" streams the file. A backup
  is refused while an update or a repair runs, and they and the reboot wait for a backup. Restoring is only
  `obhut geri-yukle`.
- `sudo obhut yedek-denetle`: `git fsck` of every repository, sqlite's `integrity_check` of `gitea.db`, every
  LFS object of the database on disk, Gitea's users and tokens, the hub's counts, each share's folder; after a restore, the counts are compared with the
  backup's manifest.
- `yedek.command` (repository root) does the same over SSH from the Mac; the file lands in the Git-ignored
  `kurulum/yedek/` only when its SHA-256 matches the server's. Streaming the file needs root or passwordless
  `sudo` on the server.

---

## 8. systemd lifecycle

| Unit | Ordering and coupling | Restart |
|---|---|---|
| `tailscale-udp-gro.service` | after `network-online.target` | oneshot, `RemainAfterExit` |
| `master-firewall.service` | after `network-online.target tailscaled.service`; `PartOf=tailscaled.service`; `WantedBy=` multi-user and tailscaled; `ExecStartPost=--check` | `on-failure`, 10 s, 12 starts in 300 s |
| `caddy.service` (drop-in) | `Wants`/`After` tailscaled and `master-firewall`; `EnvironmentFile=state.env`; `ExecStartPre=+master-firewall --check` and `wait-tailnet-addr` (the state IPv4 on the interface, **DD-85**); `OnFailure=refresh-tailnet-config.service` | `on-failure`, 5 s, 3 starts in 600 s |
| `dnsmasq.service` (drop-in) | `Wants`/`After` tailscaled | `on-failure`, 5 s |
| `master-panel.service` | after `network-online.target`; Unix socket only; root with `ProtectSystem=full` (`/usr`, `/boot` and `/etc` read-only except `WG_CONF_DIR`), `NoNewPrivileges`, `ProtectHome`, `PrivateTmp`, kernel protections, `AF_UNIX/INET/INET6/NETLINK` | `on-failure`, 3 s |
| `master-files-panel.service` | after `network-online.target`; `RequiresMountsFor=SERVER_ROOT`; the Files account; sandbox in §3.8 | `on-failure`, 3 s |
| `master-paylasim.service` | after `network-online.target`; `RequiresMountsFor=SERVER_ROOT`; the Files account; `LoadCredential`; loopback only | `on-failure`, 3 s, 5 starts in 600 s |
| `master-indirme.service` (Quadlet) | `Wants`/`After` `network-online.target master-firewall.service`, no `Requires=` on the firewall; the guard check and the bind anchor in `ExecStartPre`; `WantedBy=multi-user.target` (§4.1) | `always`, 10 s |
| `refresh-tailnet-config.timer` | `OnBootSec=2min`, nightly 03:00 with up to 55 min delay | — |
| `master-duvar-denetim.timer` | `OnBootSec=10min`, hourly | — |
| `master-share-network.timer` | every 30 s on the clock (`OnCalendar=*:*:0/30`); the service starts only while `SHARE_STATE_FILE.pending` exists (**DD-304**) | — |
| `master-settings-guard.timer` | every 2 s while a change is pending; once 15 s after boot | — |
| `apt-daily-upgrade.timer` (drop-in) | `APT_UPGRADE_TIME` with up to 30 min delay | — |
| `wg-quick@wgN.service` (drop-in) | `Wants`/`After` `master-firewall`; `ExecStartPre=+master-firewall --check` | the package's; a failed enabled network is reopened by the address refresh |
| Transient: the settings, share and download workers, `INDIRME_UNIT-guncelle`, `GUNCELLEME_UNIT`, `ONARIM_UNIT`, `master-yeniden-baslat` | started by the backend or a tool with `systemd-run`, collected when done | — |

Invariants:

- Restarting tailscaled re-applies the firewall and leaves every service running (**DD-223**). Caddy
  restarts only on an address change, its own failure or the operator's request.
- `state.env` is parsed by bash and by systemd: plain `KEY=value`, no spaces around `=`, lists in double
  quotes. There is no separately rendered environment file (**DD-61**).
- After a reboot every enabled unit comes back, the download service included (also after "Durdur"); a
  network switched off and a stopped WireGuard stay so.

---

## 9. What Obhut refuses

- **No reconcile or self-healing engine.** No probe restarts services on its own, no canonical copies or
  restore manifests revert files, no restart-cooldown stamps (systemd's start limits do it), no disk or
  inode monitor in the installer, no installer-stage rollback machine for DNS or Caddy (a failed stage 6
  leaves them masked). Repair is `master-onar` on request; the watchdogs of §7.3 are the whole list.
- **No migration and no older generation.** No upgrade of a generation 1 or 2 host, no compatibility
  options, no redirects for old addresses (§2.2).
- **No application engine.** No Compose or Kubernetes file, catalogue, package or container of the operator's
  choosing; the download service and the Git server are the two containers and their units are fixed.
- **No unsafe container.** No privileged mode, devices, host namespaces, host networking, engine sockets,
  system-path mounts or images built on the server; no automatic image update; no container egress to the
  tailnet, private ranges or the host.
- **No internet side** besides the tunnel hub's agent port (**DD-299**). No public names (except the optional
  name agents and WireGuard devices dial, under which nothing is served, **DD-305**), certificates,
  internet sites or WAN port for Konsol, WebDAV or qBittorrent's interface; the torrent port is the one WAN
  publication, and only while switched on.
- **No account.** No Konsol user, password, session, setup code or sign-in page; the tailnet decides.
- **No TCP for Konsol's root backend**, no Caddy admin on TCP, no default credential, no debug switch and
  no route outside the table (§6.5).
- **No operator firewall rules.** The policy is fixed (§3.6).
- **No public DNS writes, tunnels other than Transmitter's hub, NAT discovery, upstreams other than `127.0.0.1` and Konsol's socket,
  HTTP/3 or WAN port 80.**
- **No Tailscale account change.** ACLs, grants, DNS settings and exit-node approval are the operator's
  (§10).
- **No Docker** (**DD-152**) and nothing from the operator's workstation on the server (**DD-143**).
- **No other software's firewall chains** are deleted or flushed; no UDP-only decision is silently widened.

---

## 10. Manual Tailscale admin steps

The installer prints these and cannot perform them:

1. **DNS → Nameservers → Add nameserver → Custom:** the Tailscale IPv4 printed at the end of the run.
2. **Restrict to domain:** on, with `LOCAL_DOMAIN`; without it the tailnet sends all DNS to this host,
   which answers `REFUSED` outside the local domain unless forwarding is on.
3. **Machines → this host → approve the exit-node route.**
4. **Key expiry:** decide whether to disable it for an always-on server.

dnsmasq and Caddy follow the current `tailscale0` address, so after a re-registration only step 1 needs
the new address. Who may administer the server is decided here too: every tailnet device that reaches
`panel.<domain>` or `indir.<domain>` manages it without a password; restrict Konsol, the download
interface and SSH to administrators and give share recipients only the WebDAV port.

---

## 11. Success criteria

A run is successful when all of these hold on the host. Stage 7 checks those marked ✓ itself.

**Base and Tailscale**

1. `tailscale status --json`: `BackendState=Running`, `Self.Online=true`; the preferences advertise the
   exit node, SSH, stateful filtering and netfilter mode on.
2. ✓ `net.ipv4.ip_forward` is 1; IPv6 forwarding is 1; the buffer floor and BBR read back (warnings).
3. `state.env` holds a valid `TAILSCALE_IPV4`; `NESIL_FILE` holds `3`.
4. ✓ `podman info` works.

**Names and edge**

5. ✓ Every name of `SERVICE_NAMES` answers `TAILSCALE_IPV4` at `127.0.0.1` and at `TAILSCALE_IPV4`; an
   out-of-domain query is `REFUSED` unless forwarding is on.
6. dnsmasq listens on `127.0.0.1:53` and the Tailscale address only and serves no DHCP.
7. Caddy listens on the Tailscale address only (80 and `SHARE_PORT`).
8. ✓ The root backend and Caddy's admin are sockets with the expected owners and modes; the Files account
   cannot connect to either; `127.0.0.1:2019` is closed; `systemctl reload caddy` works.

**Konsol gates**

9. ✓ `/` on the tailnet name requested from the server itself through Caddy is 403 with the device
   check's text; the device check gives the socket's own request 204, a request forwarded for the WAN
   address 403 and one forwarded for another tailnet address 204.
10. ✓ Both backends refuse a missing `X-Konsol` and a foreign Host with 403; a program running as the
    Files account reaching Konsol through Caddy's tailnet address gets 403; the root backend has no TCP
    port at all.

**Built-ins**

11. ✓ The Files backend answers on loopback and runs as `DOWNLOADS_UID`, never root.
12. ✓ WebDAV runs as `DOWNLOADS_UID`, answers an anonymous request with 401 on loopback, and
    `paylas.<domain>` and `TAILSCALE_IPV4:SHARE_PORT` answer 401; `paylas.<domain>` resolves to the
    Tailscale address.
13. Each account opens only its folder; a read-only share refuses writes; a disabled or expired share is
    refused (see [folder-shares.md](folder-shares.md)).
14. ✓ The download service is active, its interface answers on `127.0.0.1:INDIRME_WEB_PORT` without a
    sign-in, `indir.<domain>` resolves to the Tailscale address and answers the server's own request 403.
15. ✓ `master-wg version` works and the kernel module and drop-in are in place; every enabled network
    listens on its registry port with its server address.

**Firewall**

16. ✓ `master-firewall --check` passes, the container guard included.
17. `INPUT` holds exactly one jump to `MASTER-SETTINGS` (first) and one to `MASTER-INPUT` (behind
    `ts-input`); `FORWARD`/`POSTROUTING` one jump each to `MASTER-FORWARD`/`MASTER-NAT` only while
    WireGuard networks are active; a third-party rule in `INPUT` or `FORWARD` survives a run; tailscaled's
    chains are untouched; the active SSH session survives the apply.

**Lifecycle and idempotency**

18. `systemctl restart tailscaled` re-applies the firewall and leaves every service running.
19. After a reboot: the core units, the download service and every enabled WireGuard network run, every
    name resolves, Konsol, WebDAV and the download interface answer; `systemctl --failed` is empty.
20. A second run with the same inputs changes no byte of a generated file, restarts nothing that did not
    change and preserves the WebDAV registry, WireGuard's files, the pinned image and qBittorrent's
    settings.
