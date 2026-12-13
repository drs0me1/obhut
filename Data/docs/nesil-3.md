# Generation 3: a download server

Status: in progress on the branch `nesil-3` (direction accepted on 2026-12-11). This document is the plan
and the place where progress is tracked, as [`rebuild.md`](rebuild.md) was for generation 2: a phase's
checklist is ticked in the commit that does the work. Until the branch is merged, `main` stays generation 2
and installable; on this branch the other documents describe generation 3 (phase 6).

## 1. What changes

Generation 2 can run any software from its Compose or Kubernetes file. The operator needs one thing: a
server that downloads with qBittorrent, shares the downloads folder over WebDAV with a media player on the
tailnet, and is a Tailscale exit node and a WireGuard server. The general application engine is more than
half of the root backend (9,752 of 17,252 lines in `panel/`, 7,695 of 18,916 lines of Python tests, about a
quarter of Konsol's sources) and most of what makes Konsol hard to read.

Generation 3 is that one server:

- **qBittorrent is built in**, as one fixed Quadlet unit the installer writes. Obhut no longer reads
  Compose or Kubernetes files and adds no other application. The rule "nothing in the shipped tree names
  an application" (DD-271, DD-273) is given up, on the operator's word.
- **The tailnet is the only way in.** The media player reaches WebDAV over Tailscale. Public HTTPS names,
  Let's Encrypt, the WAN side of the shares and Konsol's public name are removed. The internet reaches SSH,
  WireGuard's UDP ports and, if the operator opens it, the torrent port. Nothing else.
- **Konsol has five sections:** Genel, Servisler (İndirme, Git), Dosyalar, Bağlantı, Sistem (four at first: Genel
  and the name Bağlantı came with DD-298; Git became a sixth with DD-301, and a tab of Servisler with DD-302).
- **Still Podman, no Docker** (DD-152's measured reasons hold: Docker's own repository, daemon settings
  and firewall chain, and 110–150 MB of memory for the engine). No Portainer: with one container, its
  state, log and three actions fit on one card.
- **RAR archives open in Dosyalar** again (removed without a replacement by DD-152 and DD-267).

## 2. Ground rules

rebuild.md's ground rules 1 to 3 and 6 to 8 carry over unchanged: no compatibility layer (clean installs
only, `OBHUT_NESIL=3`, stage 0 refuses a generation 2 host), remove and do not disable, no back doors,
single sources of truth, the security floor, smallest complete step.

## 3. Decisions

Taken by the operator on 2026-12-11.

| | Decision |
|---|---|
| **N1** | Generation 3, clean install, built on its own branch |
| **N2** | qBittorrent is the one application, fixed and named in the tree; the general engine is removed |
| **N3** | The media player connects over Tailscale; no public name or certificate anywhere |
| **N4** | Podman stays; no Docker, no Portainer |
| **N5** | WireGuard stays as it is (DD-272, DD-291) |
| **N6** | RAR extraction in Dosyalar; the tool is chosen after a test on the test host |
| **N7** | No backup or restore of server state (DD-143 stands); reversed by DD-306 (3.8.0) once the server carried the Git data and tunnels |
| **N8** | No Konsol account: the tailnet is the only gate |
| **N9** | Sistem dosyaları, the firewall rule editor and İşlem geçmişi go; Yerel adlar stays |
| **N10** | The torrent port is closed at install and opened by a switch in İndirme |
| **N11** | (2026-12-12, DD-299) Obhut is the one place the server's work is run: Transmitter, the operator's tunnel, comes in as a system service with its sources in this repository; its agent port (TCP 443) is open to the internet. The operator's Git server is to follow; nothing is built for it yet |

## 4. Target

### 4.1 The qBittorrent unit

Taken from the unit generation 2 generated on the test host (Podman 5.4.2, running since November):

- `master-indirme.container` and `master-indirme.network` in `KONTEYNER_BIRIM_DIR`, written by
  `panel/master_indirme.py` in stage 6. Image `ghcr.io/linuxserver/qbittorrent` pinned by digest in
  `INDIRME_STATE_DIR/imaj`, `Pull=never`; the installer pulls the pinned digest, Konsol's update pulls a new
  one only on confirmation (DD-214).
- Environment: `PUID`/`PGID` = the downloads uid and gid (so Dosyalar and WebDAV read what it writes), `TZ`,
  `WEBUI_PORT`, `TORRENTING_PORT`. No secret.
- Volumes: its settings folder under `STATE` data, and `DOWNLOADS_PATH` (`/srv/downloads`) through the bind
  anchor (DD-226).
- Web interface on `127.0.0.1:INDIRME_WEB_PORT` only, behind a Caddy site `indir.<domain>` on the tailnet.
- **No sign-in of its own.** qBittorrent prints a temporary password in its log on first start (seen four
  times in the test host's journal). The installer seeds `qBittorrent.conf` so the interface trusts the
  bridge's gateway; the tailnet is the gate, as it is for Konsol. The log view therefore never carries a
  password.
- The container guard stays (egress only to the internet, DD-224; WAN DNAT dropped, DD-294). The torrent
  port is one fixed raw port, closed by default, opened to the internet by a switch in İndirme.

### 4.2 Konsol

| Section | Contents |
|---|---|
| **Genel** | What needs attention (each with its tab), the download service, the open shares, Tailscale and WireGuard, the server's resources and facts (DD-298) |
| **Servisler** | İndirme and Git in tabs (DD-302). İndirme: qBittorrent's state, "Aç", start / stop / restart, the torrent port switch, the log, the image update, CPU / memory / network |
| **Dosyalar** | Sunucu klasörleri (with "Buraya çıkar" on an archive), Çöp kutusu, Paylaşımlar (Tailscale only), Depolama |
| **Bağlantı** | Tailscale (the device, the exit node), WireGuard (networks, devices, QR codes), Yerel adlar, Genel ad (DD-305), Tüneller (DD-299) |
| **Sistem** | Sağlık (check and repair), Güncellemeler, Sunucu (with restart), Yedek (DD-306) |

### 4.3 What stays underneath

`kur.sh`, `install.sh` stages 0–7, `common.sh`, the firewall, Tailscale, dnsmasq, Caddy (tailnet sites
only), the Files backend, folder WebDAV, `master-wg`, `master-onar`, `master-guncelle`, `sudo obhut`, the
settings transaction for what can cut the operator off (firewall, WireGuard, the local domain), the
container guard and the bind anchors, live events, the route table with its generated files.

## 5. Removed for good

- **The engine:** `master_yaml.py`, `master_compose.py`, `master_kube.py`, `master_inspector.py`,
  `master_generator.py`, `master_applications.py`, `master_container_worker.py`,
  `master_container_manager.py`, `master_containers.py`, `master_container_config.py`,
  `master_podman_api.py`; application records, the loopback pool, drafts, jobs, image cleanup.
- **Konsol:** Uygulamalar, Uygulama ekle, each application's page, Podman and the container page, Erişim
  (Genel, Adresler, access rows), Gelişmiş, Genel Bakış as generation 2 had it (applications, resources, network; DD-298 brings a
  smaller Genel back as the first page), Uyarılar as a page of
  its own if Sağlık covers it.
- **The internet side:** `master_https.py`, the WAN Caddy sites, TLS-ALPN on 443, the shares' WAN scope
  (registry schema 5: one connection policy per folder), plain-HTTP WAN WebDAV, the public sign-in budget.
- **The Konsol account (N8):** `master_auth.py`'s account and sessions, the sign-in page, `master-konsol`,
  Sistem → Hesap. The tailnet is the only gate; Caddy still asks the backend before every request so that
  only the tailnet site's own pages can call it (the `X-Konsol` header and Host check stay).
- **Sistem dosyaları (N9):** the root file view, its unit and socket. **The firewall rule editor (N9):** the
  firewall is fixed (SSH, WireGuard's ports, the torrent port's switch). **İşlem geçmişi (N9).**
- **Kept (N9):** Yerel adlar (local names and the upstream DNS), under VPN (Bağlantı since DD-298).

## 6. Phases

Each phase ends with the checks of section 7.

### Phase 1 — remove the engine and the internet side (backend)

- [x] Delete the engine modules and their tests; `master-panel`, `master_api.py`, `master_erisim.py`,
      `master_publications.py`, `master_settings.py`, `master_obhut.py`, `install.sh`, `firewall.sh`,
      `refresh-tailnet-config`, `defaults.env` no longer refer to them
- [x] Remove public names, certificates and the shares' WAN scope
- [x] `OBHUT_NESIL=3`; stage 0 refuses generation 2
- [x] `py_compile`, unit tests and bats pass on what is left (one bats test stays red until phase 3: the committed Konsol build no longer matches the regenerated `sema.ts`; green again since phase 3)

### Phase 2 — qBittorrent built in

- [x] Templates, defaults, stage 6 (pull, seed settings, units), stage 7 proof
- [x] Routes: state, action, log, image update, torrent port; `master-onar` step; `sudo obhut indirme …`
- [x] Tests for each

### Phase 3 — Konsol

- [x] Regenerate `sema.ts`; remove the pages of section 5
- [x] İndirme; VPN, later Bağlantı (Tailscale card + the WireGuard page); Dosyalar and Sistem trimmed
      (İndirme's CPU / memory / network and the exit node's approval on the Tailscale card came in 3.1.0)
- [x] Browser suites rewritten for four sections; layout audit
- [x] Five sections (DD-298): Genel first, VPN renamed Bağlantı, the phone's "Daha fazla" sheet removed

### Phase 4 — RAR

- [x] Tool chosen on the test host (RAR5, multipart, a password-protected archive refused cleanly): `unar` (DD-296; RAR4 verified live on the first install)
- [x] Sandboxed extraction job in the Files backend, bounded in size and count; "Buraya çıkar"

### Phase 5 — live

- [x] Clean install on the test host through `kur.sh` (2026-12-12, 3.0.0: all repair checks green after a reboot; a RAR4 archive extracted through the Files API)
- [ ] A torrent downloaded, opened from a WebDAV client over Tailscale; exit node; a WireGuard device

### Phase 6 — documents and versions

- [x] `contract.md`, `architecture.md`, `CLAUDE.md`, `README.md`, `tests/README.md`, the reviewer agent and
      Cursor rule rewritten for generation 3; generation 2's entries moved to the archive
- [x] `DD-295` (the direction) and entries for what is non-obvious; `CHANGELOG.md` 3.0.0; `V2_VERSION`

## 7. Checks at the end of every phase

Static checks, `bats tests`, the Python unit tests (only the known macOS failures), the generated files in
step with the route table, the committed build in step with its sources, and the browser suites of every
screen touched (`.claude/skills/sinama`).

## 8. Transmitter (N11, DD-299)

Phases in order; each leaves the branch installable.

- [x] **T1 — built in, unchanged.** Sources in `tools/transmitter/`, programs in `transmitter/` with their
      digests, `master-tunel.service` on `WAN_IPV4:443` and loopback management, the firewall's port, repair,
      health and `sudo obhut` (3.2.0)
- [ ] **T2 — live.** On the test host: an agent installed from the work machine's console connects to the bare
      address with the pinned certificate (done 2026-12-12: the work machine's agent connected), and a tunnel
      carries SSH (the operator tests this last)
- [x] **T3 — trimmed for Obhut.** Removed from the program: its web panel, password and session, the hub's move
      to another server, ACME, the public-address lookup, the trusted proxy, the Docker install variant, the
      development switches (`TRANSMITTER_INSECURE_SKIP_VERIFY`, `TRANSMITTER_BOOTSTRAP_AGENTS`); management on
      a Unix socket for Konsol's backend (3.3.0, DD-300)
- [x] **T4 — Konsol.** A Tüneller tab in Bağlantı (machines, tunnels, the install command, a probe), typed routes
      in `master_api.py`, Genel's connections card counts the machines online (3.3.0). Not done: a local agent
      on this server (a tunnel listening on the Tailscale address in a fixed port range, loopback targets
      refused) waits for the operator's need
- [x] **T5 — the Git server.** Gitea as the second container with Konsol's Git section, and the hub's built-in
      target `obhut` that reaches only its port (3.4.0, DD-301); its data moved from the old server by hand

## 9. Open questions

None. (The account, the four screens and the torrent port were answered on 2026-12-11: N8 to N10.)
