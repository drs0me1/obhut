# Tests

How to run every suite of Obhut's generation 3 and what each one covers. The suites are narrow,
critical-behaviour checks of the installer tree, not framework coverage. Commands run from `Data/`
unless a block says otherwise; paths are relative to `Data/`.

| Kind | Files | Needs | Changes a host? |
|---|---|---|---|
| [Static checks](#static-checks) | the whole tree | `bash`, `shellcheck`, Python 3.13, Node for the build | no |
| [Bats](#bats) | `common.bats`, `share-networks.bats` | `bats` ≥ 1.5, Bash, Python 3 | no (temporary folders) |
| [Python unit tests](#python-unit-tests) | `test_*.py` | Python 3.11+ (3.13 on the test host) with OpenSSL scrypt | no (temporary folders, fakes) |
| [Browser suites](#browser-suites-and-the-layout-audit) | `yeni-*.cjs`, `duzen-denetimi.cjs` | Node, Playwright with Chromium | no (fixture APIs) |
| [Linux namespace suites](#linux-namespace-suites) | `*-linux.py`, `settings-systemd.py` | Linux, root, the named binaries | no (private namespaces and scratch state) |
| [Live scripts](#live-scripts) | `*-live.py` | an authorized test host over SSH and Tailscale | **yes** (opt-in, scoped) |

Before calling a change done (nesil-3.md section 7, as rebuild.md section 7 before it): the static
checks, `bats tests`, the Python unit tests with only the known macOS failures below, and the browser
suites of every screen the change touches, with the layout audit.

## Static checks

```bash
for f in install.sh common.sh scripts/* ../kur.sh ../*.command; do bash -n "$f" || echo "$f"; done
shellcheck -x -s bash install.sh common.sh scripts/* ../kur.sh
python3.13 -m py_compile panel/*.py panel/master-panel files-panel/master-files-panel
cd tools/konsol-ui && npx vue-tsc --noEmit          # the interface's types (npm ci first)
```

On a Linux host with the packages: `caddy validate`, `dnsmasq --test` and `systemd-analyze verify` on
rendered files. The installer runs the first two itself (stage 6).

Two files are generated and committed; tests fail when they differ from their source:

- Konsol's API description and types come from the route table: `python3 panel/master_api.py openapi >
  docs/konsol-api.json` and `python3 panel/master_api.py ts > tools/konsol-ui/src/api/sema.ts`
  (`test_api.py`).
- Konsol's build: `cd tools/konsol-ui && npm ci && npm run derle` (vue-tsc, Vite with `lisanslar.mjs`
  writing the licence banner; a bundled package under another licence than MIT stops the build; then
  `console/yeni/kaynak.sha256`: the SHA-256 of the lines `<sha256>  <path>` for every file under
  `tools/konsol-ui` except `node_modules/`, in byte order of the path). `tools/konsol-ui/kaynak-ozeti.sh`
  prints the same digest with POSIX tools, so Bats and the browser suites check freshness without Node.
  Any edit under `tools/konsol-ui/` (a comment too) needs a rebuild. The editor bundle is built the same
  way in `tools/duzenleyici` (byte-identical for the same lockfile).

## Bats

```bash
bats tests                                   # both files
LC_ALL=C bats tests/common.bats -f 'master-wg'   # one file, tests whose name matches
```

`common.bats` (179 tests) and `share-networks.bats` (2). Under a Turkish locale run with `LC_ALL=C`:
`@test` names stay English for that reason. Some tests skip by condition: three need root (kur.sh's tree
swap and update mode, `master-guncelle`), one needs Bash 4 (`ensure_console_pages`), three need
`timeout` and one runs only where `flock` is missing; on the operator Mac four skip.

- The fixture resolves its temporary folder with `pwd -P`: macOS `/var` is a symlink and the
  no-follow readers rightly refuse it. Mode and inode checks use GNU or BSD `stat`, whichever answers;
  hashes use Python.
- The tests read files outside `Data/` too: `../kur.sh`, `../onar.command`, `../wireguard.command`,
  `../.gitignore` and `docs/`. For a Linux run copy those with the runtime tree, never `kurulum/` or a
  WireGuard profile. A root-created checkout under `mktemp -d` needs mode `0755` on that folder so the
  non-root fixture processes can traverse it; do not relax private input or credential modes.
- The backend tests start `master-panel` through `panel-harness.py` (below) with fake tools.

What they cover:

- **`common.sh` and the installer's shape:** logging, `atomic_write`, `render_template` (literal `&`,
  `/` and `\`, Bash 5.2's `patsub_replacement` kept), locks, `retry`; the OS gate (trixie, noble,
  resolute; os-release is parsed, not sourced) and the OS-divergence markers against architecture.md's
  table; apt (no kept downloads, no Docker, `unar` from the distribution's own repository for RAR
  archives (DD-296), the Caddy-repository outage rule, masked edge installs, the system upgrade on every
  run); sysctl drop-ins, TCP congestion control, the UDP buffer floor; every template placeholder filled;
  a config newer than its unit forcing a restart; `defaults.env` without unread keys; pipe consumers that
  never exit early under `pipefail`; no assertion relying on a bare negation (Bash 3.2).
- **Stage 0 and the generation gate:** the domain asked on the server until valid and confirmed before
  the first write, a confirmed or previous name kept, update mode never a first install; an older Obhut
  refused before any write and this generation marked (DD-271); no migration cleanup anywhere.
- **The built-ins:** Files and folder WebDAV rendered straight into the unit folder, run as the
  downloads uid with their sandbox, the private state hidden from them (DD-225), the share's site and
  name written with the base and through Konsol's choices, stage 7 proving both and their addresses;
  the Files backend's folder, trash, text, upload and download rules against a real process.
- **The download service:** the base's first container behind Konsol's device check (DD-295), its bind
  sources pinned by the base helper (DD-226), Podman installed and checked with no API socket, engine or
  auto-update.
- **The firewall and the tailnet:** project chains only, no Docker chain, ports and chains from state,
  the WAN allow count from one list, `--check` on IPv4 and IPv6 shapes, staging cleanup, `ts-input`
  precedence, the hourly check; `refresh-tailnet-config` (Caddy state and the firewall unit only, the
  boot and nightly timer), `wait-tailnet-addr`, Caddy's `OnFailure`.
- **WireGuard built in:** tool, drop-in, folder and kernel module after install with no network;
  `master-wg` (add, remove, dns, png, info, reset, `net-add`/`net-remove`, `--if`, network settings, a
  read-only folder), stopping and starting WireGuard as a whole, the settings worker's caller mode (the
  held install lock and the applying change's id), a pending Konsol setting blocking the verbs that
  change WireGuard's state, the backend's WireGuard routes (and none for the planned
  actions), the firewall's rules per network and its refusal of an untrusted registry,
  `wireguard.command` (talks to the server only, bash 3.2) and the `kurulum.env` template.
- **Konsol:** the backend's modules installed and wired (route table, live events), Caddy's
  `forward_auth` device check (only another tailnet device passes), a pinned Host and at most 16
  connections to the root backend, private sockets for the backend and Caddy's admin API, the build at
  the console's root and its freshness, the CSP, the editor bundle, the marks and the app manifest; the
  browser suites' layout audit wiring.
- **Root tools:** `kur.sh` (the public repository, the runtime tree, the atomic swap, no swap under a
  running install, update mode pinned to a commit), `master-guncelle` (a fake `curl` first on PATH; only
  the confirmed commit's `kur.sh`, over HTTPS), `master-onar` and `onar.command`, `obhut`, the release
  and build numbers.
- **No switch for tests:** the shipped tree names none of the removed test switches, no Python program
  reads an environment value other than `STATE_FILE`, and no hidden option exists besides
  `master-onar --kaynak` (Konsol's own repair start).
- **`share-networks.bats`:** the tailnet site passing the client address for the failure budgets, and
  the installer wiring the recovery of an interrupted share change.

## Python unit tests

```bash
PYTHONDONTWRITEBYTECODE=1 python3.13 -m unittest discover -s tests -p 'test_*.py'
(cd tests && python3.13 -m unittest test_indirme test_extract)          # some modules
python3.13 -m unittest discover -s tests -p 'test_share*.py'             # by pattern
```

411 tests. Use Python 3.11 or newer with OpenSSL's scrypt: macOS's `/usr/bin/python3` (3.9) parses
neither the runtime's nanosecond timestamps nor has scrypt; the test host runs 3.13. The suites use
temporary folders, temporary Unix sockets, fake tools and documentation addresses only.

**Known macOS-only failures (seven):** six tests of `test_text_edit` call `os.listxattr`/`os.setxattr`,
which exist only on Linux; `test_onar.RepairTests.test_address_change_hands_over_to_refresh_tailnet_config`
runs `refresh-tailnet-config`, whose `sed -i` is GNU's. Nothing else may fail. Four tests skip unless run
as root on Linux: three of `test_onar.CommandTests` need root, one Linux peer credentials (`SO_PEERCRED`).

**Test-only values stay outside the shipped tree** (rebuild.md ground rule 3). `panel-harness.py`
(never installed) runs `master-panel`'s own `main()` with `--tools DIR` (the test's fake tools first on
the base tools' PATH, `TOOL_PATH`), `--active-window` and `--sample-seconds` (WireGuard's "Bağlı"
window and the samplers' period); everything after them goes to `master-panel`. In-process tests patch
module constants (`TOOL_PATH`); the backends' arguments carry only their real options.

### The download service and the container guard

| Module | Covers |
|---|---|
| `test_indirme.py` | The download service's units (pinned image, the web interface on loopback, the guard and the bind helper before start), the torrent port published only with its marker, no unit without a pinned image, bad values stopped before a file is written, a reload only when a file changed; opening and closing the torrent port (marker, guard, restart; a failed guard leaves it closed); the seeded settings trusting only the bridge and keeping an existing file; the image update check and job (same digest current, an unreachable registry not an update, a failed pull keeping the pin); log lines that may carry a password dropped |
| `test_git.py` | The Git server's units (pinned image, the web interface on loopback, its data, the account's uid, the guard before start), no unit without a pin for the current tag, the Files account refused, the locked `app.ini` only where none exists, the repository count |
| `test_container_network.py`, `test_container_dns.py` | The container guard's nft policy: the download service as its input and its torrent port the only way in, a raw publication only as its own DNAT, a port published outside Konsol's bridges closed to the internet, egress only to the internet in `VPN_BLOCK_DEST4` order, the host closed but bridge DNS, fail closed on a bad list, health detecting a changed rule |
| `test_container_binds.py` | Bind sources pinned at start: the bound folder is the walked one even when swapped for a link; links, hidden, outside and `..` sources refused; anchors released |

### Settings, the firewall and the tailnet

| Module | Covers |
|---|---|
| `test_settings.py` | The settings transaction with its three sections (DNS, the domain, WireGuard), each alone: plan (nothing written, the same refusals as apply), confirmation and its deadline across a reboot, a forged id or a client off the tailnet unable to confirm, DNS-only commits, rollback after a failed restart or a crash, a rollback that keeps failing waiting for the operator |
| `test_stage4_dns_json.py` | DNS family projections, the domain's apply and rollback keeping the family, controlled JSON failures of the backend, the worker and the CLI |
| `test_firewall_wan.py`, `test_tailnet.py` | The firewall's WAN shell functions with fixtures (only SSH, Tailscale and WireGuard open, a stale WAN accept caught, cold rescue), the tailnet allowlist with only the base's entries and Self-only PeerAPI discovery |

### Konsol's backend and the root tools

| Module | Covers |
|---|---|
| `test_api.py` | Every route has its handler; the committed OpenAPI file and TypeScript types are what the table generates; the schema check refuses wrong shapes; routes answer with their declared shapes; nothing outside the table answers but the device check, which passes only the local socket and a remote tailnet device; removed routes are 404; the storage route |
| `test_olaylar.py` | Live events: one producer for every stream, changed topics only, slow topics in their own thread, the per-channel limit, headers, frames, heartbeats; the update and the repair as jobs, the pending change |
| `test_resources.py` | Resources (unknown is never zero), Host, header and origin gates, a relayed request only from another tailnet device, private sockets and peer credentials, the health card's aggregate |
| `test_tunel.py` | Konsol's client for the tunnel hub's socket (DD-300) against a fake hub on a Unix socket: replies passed through, a new machine without its token, the hub's refusals with their status and words, 502 for anything else, 503 when the hub is missing |
| `test_wireguard.py` | WireGuard's routes: gates, path parameters, request shapes, the `master-wg` argument lines, audit lines, the stopped marker, the port offered for a new network, a stale page |
| `test_yedek.py` | The backup (DD-306): a round trip between two temporary installs (real gpg where installed), shares bound to their remade folders, qBittorrent's settings without its torrents, Gitea's account counts, a wrong passphrase, another local domain, a used server, a declined restore, a missing part or a Gitea that does not start again, a short passphrase, a pending change, old backups pruned, a newer build or Gitea refused, the check against the manifest; Konsol's run (the passphrase file read and removed, its progress, a vanished unit), the root backend's start (a private file, never in argv), its refusals, the listing and the download link without `X-Konsol` (same origin only, nothing else let through) |
| `test_update.py`, `test_onar.py`, `test_obhut.py` | The update check (pinned commit, cache, back-off, the generation gate) and its start; `master-onar` with fake tools (check-only changes nothing, repair touches only what is broken, a stopped WireGuard left alone, `--duvar`) and the reboot; every `obhut` command against a fake backend and its socket client against the real one; the backup's passphrase asked on a terminal and twice, a declined restore running no installer |
| `test_stage4_health.py`, `test_backend_hardening.py` | The health card's decisions (required units, WireGuard networks, Tailscale shapes, a pending or stuck change, boot links), a connection burst before the accept loop and reserved names in Files |

### Files and folder shares

| Module | Covers |
|---|---|
| `test_text_edit.py`, `test_files_upload.py`, `test_stage3_files.py` | The text editor's save (version, encoding and line endings kept, owner/mode/xattrs copied, atomic), the upload reserve, the trash never entering a mounted disk, deep JSON and idle connections |
| `test_extract.py` | "Buraya çıkar" (DD-296) with fake archive tools: refusals before anything is written, the staging folder never surviving, links and special files dropped, the free name, one job at a time |
| `test_shares.py`, `test_share_connections.py`, `test_stage3_share_paths.py` | Real HTTP and descriptor isolation of WebDAV, schema 5 only (an older registry fails closed and is never rewritten), the one connection policy, partial saves, RW acknowledgement, rollback, path conflicts |
| `test_webdav_connections.py`, `test_webdav_networks.py`, `test_stage3_webdav.py` | Per-connection authorization over loopback sockets, attempt and connection budgets, forged forwarded headers, the loopback-only listener, concurrent logins and late preconditions |
| `test_install_hardening.py` | The installer's selective permission repair through pinned descriptors: unsafe parents, replacement races, hard links, special files |

## Browser suites and the layout audit

<!-- nesil-3: browser suites updated after phase 3 -->

Konsol's Playwright suites drive the committed build in `console/yeni/` under the production CSP read
from `templates/Caddyfile`, with fixture replies for every API, and fail on any console error, CSP
violation, page error or layout finding. They never contact a server and prove no server-side change.
Playwright lives outside the repository (on the operator Mac it is a global npm package):

```bash
PLAYWRIGHT_MODULE="$(npm root -g)/playwright" node tests/yeni-ui.cjs
```

`PLAYWRIGHT_MODULE` points at the Playwright module, `PLAYWRIGHT_CHROMIUM` at a browser executable,
`KONSOL_URL` overrides a suite's address. Screenshots go to a fresh temporary folder, printed at the end.
The `yeni-*` suites share `yeni-harness.cjs`: a static server laying the build out as the installer does
(the build's files at the root, the editor bundle and the marks from `console/` beside them), the
held-open event stream, fixture tables and handlers, and the request log with POST bodies and the build
check (`kaynak.sha256` and the licence banner).

| Suite | Port | Covers |
|---|---|---|
| `yeni-ui.cjs` | 8768 | The frame, Genel and Servisler (İndirme, the Git tab on a phone, the "⋯" menu): `/` opening Genel, the five sections, Genel's list of what needs attention with its tabs, its cards and no action (1440 and 390), Sistem's count and the top bar's chip, the sidebar's cards, the event stream and polling fallback, İşlemler, the pending banner, the new-build notice (a number alone changes nothing; new files reload the page; a draft waits), the command palette, the theme button, the skip link, phone bars (five sections, no sheet), a tab strip showing its chosen tab at 320 px, the app manifest and no service worker, any other address (`#/vpn`, `#/indirme`, `#/git` too) landing on Genel; İndirme's states in words, its actions with their busy state, errors and focus, the torrent port asked first when opening, the image check on a click and the update followed to its end, the log on demand, a 503, the worst values at three widths |
| `yeni-wireguard-ui.cjs` | 8772 | Bağlantı: the tabs Tailscale (the connection's state from the health check, the addresses and names, the links to Tailscale's admin console), WireGuard (off after install, networks as tabs with "Ağ ekle" right after the last one, devices, the planned actions with their bodies and the typed word, QR codes and profiles fetched only on a click and revoked, polling only while visible) and Yerel adlar (the managed names read-only with their owner, the draft of records and forwarding with its exact bodies, the local domain with its 300 s confirmation) |
| `yeni-sistem-ui.cjs` | 8773 | Sistem: Sağlık with only what needs attention, everything behind its toggles, repair and Onarım kaydı; Güncellemeler with the version, the build and the update job; Sunucu with the facts and the reboot; Yedek with the backups, the download link, the passphrase twice and a run |
| `yeni-dosyalar-ui.cjs` | 8775 | Dosyalar: Sunucu klasörleri with an in-memory files backend (uploads, moves, the real editor bundle under the CSP, "Buraya çıkar" on RAR files with its refusals, its job followed to its end and the job's working folder hidden only while it runs there), Çöp kutusu, Depolama, the head's "Geri" and "Genel" |
| `yeni-tunel-ui.cjs` | 8777 | Bağlantı → Tüneller (DD-300): the hub's facts, machines and tunnels in each state, adding a machine with its install commands and no token, a new install command, the display name, services with a probe, a scan and a tunnel from a service, tunnels added, edited, switched and removed with their exact bodies, a machine removed with the typed word, Genel's row, the empty and unreadable hub |
| `yeni-paylasim-ui.cjs` | 8776 | Dosyalar → Paylaşımlar: one card per share with its state, the switch, permission and duration saved at once with their exact bodies, writing asked first, the create and edit sheets, removal with the typed word, deep links |

Each suite checks its screens at 1440, 390 and 320 px in both themes with no style attribute and no
horizontal scroll.

**Layout audit (DD-270).** `duzen-denetimi.cjs` measures one page state: a horizontal page scroll, an
element past the window's edge outside a scroll box, content spilling over its box, content cut off
without an ellipsis, an ordinary word (12 characters or fewer) broken across lines, text or controls
drawn over each other, an open dialog that neither fits the window nor scrolls, and a scroll box whose
content is 1 to 3 px larger than it (a stray scroll bar where the system shows scroll bars). Ellipses and long
tokens wrapping in their box (addresses, digests) are counted, not reported. Every screenshot of the
`yeni-*` suites runs it at the screenshot's width. The sweep measures every screenshot's state again at
320, 360, 390, 768, 1024, 1280 and 1920 px:

```bash
KONSOL_DUZEN=tara KONSOL_DUZEN_CIKTI=/tmp/duzen.jsonl \
  PLAYWRIGHT_MODULE="$(npm root -g)/playwright" node tests/yeni-ui.cjs
```

`KONSOL_DUZEN_CIKTI` collects one JSON line per state, `KONSOL_DUZEN_ATLA` (a pattern of screenshot names)
leaves out a state that a resize changes, `KONSOL_DUZEN=0` turns the audit off. The harness waits for
every finite animation before a screenshot.

## Linux namespace suites

Linux and root; each refuses the host's network namespace or works only in private temporary state, and
changes no installed service, account or host firewall. A missing prerequisite is an error, never a pass.
Do not run them concurrently with an installation or another test on the same host.

```bash
unshare --net --fork python3 tests/firewall-linux.py
unshare --net --fork python3 tests/containers-network-linux.py
unshare --net --fork python3 tests/settings-linux.py
unshare --net --fork python3 tests/settings-domain-linux.py
python3 tests/settings-systemd.py
python3 tests/install-hardening-linux.py
```

- `firewall-linux.py` (iptables, ip6tables, iproute2): real packets through nested veth namespaces: the
  tailnet allowlist in both families, a second NIC's default deny, a WAN that serves nothing but SSH,
  Tailscale and open WireGuard ports (443 and WebDAV's port stay closed), WireGuard host isolation,
  forwarding and NAT, a stopped WireGuard and a closed network, clean and repeated applies, stale rules
  repaired, third-party chains untouched, cold recovery from invalid input.
- `containers-network-linux.py` (iproute2, nftables): the container guard with Netavark-shaped
  DNAT/SNAT: a port on `127.0.0.1` needs no permit, a publication on the Tailscale or WAN address passes
  only as its own DNAT from its own interface (TCP and UDP), every other port, interface or address finds
  no permit, egress to the internet only, nothing on the host but DNS on the bridge, a missing value
  keeps the previous table, foreign tables preserved.
- `settings-linux.py` (iproute2, dnsmasq, dig): the settings worker's DNS section against real dnsmasq
  in dummy interfaces: local names, forwarding, private-zone isolation, immediate DNS commit and rollback
  after a failed apply.
- `settings-domain-linux.py` (Caddy, dnsmasq, dig, curl, setpriv): real Caddy and both backends
  against scratch files: the domain's apply, rollback and confirmation, Caddy reload, the Host gates and
  Caddy's device check (`/cihaz-denetle`).
- `settings-systemd.py`: the settings worker and its guard as real transient systemd units with a
  scratch pending record.
- `install-hardening-linux.py` (util-linux): real ownership and competing or inherited `flock`, `master-wg`
  against a private state file with a stand-in `systemctl`.

The download service's real Podman and Quadlet lifecycle is not a namespace suite: it is the live check
on the test host (nesil-3.md phase 5).

## Live scripts

Opt-in acceptance against an authorized, disposable test host. They are **mutating**: each creates only
its own scoped fixtures, cleans them up and verifies the registry it touched afterwards (by SHA-256), but
share edits restart WebDAV and interrupt every transfer and playback; run outside active use and never
beside an installation or a manual share edit. Credentials stay in memory and SSH standard input and are
never printed.

| Script | Runs | Checks |
|---|---|---|
| `backend-hardening-live.py --host H` | from another tailnet device (Konsol answers only one), over SSH | 100 requests to Konsol and to Files with 20 parallel clients through Caddy and 120 cold requests on the root socket; one temporary RO Tailscale share reading a 256 MiB file with SHA-256 and cgroup memory samples (no OOM), parallel PROPFIND and a range |
| `shares-live.py prepare\|verify <manifest>\|cleanup <manifest>` | **as root on the host** | Installed services through the Files backend on loopback and the root socket, with two scratch accounts and a random `/srv/dav-test-*` folder; keep the printed manifest to verify after a re-run or reboot and to clean up |

Neither certifies a fresh installation, a reboot, native Finder/Infuse clients or the download service
on its own; record what was actually run in the change's DD entry and `CHANGELOG.md`.

**Host acceptance after an install** (Debian 13 or a supported Ubuntu) is separate: DNS answers on
loopback and on the Tailscale address, `master-firewall --check`, the built-ins and their addresses
(`panel.`, `indir.` and `paylas.` on the tailnet; the server's own request to `indir.` answers 403),
WebDAV PROPFIND and read-only refusal, and the public ports: WAN SSH, Tailscale UDP, each open WireGuard
network's UDP port, and the torrent port only while it is switched on.

## Pitfalls

- `tailscale status --json` `.Self.ExitNodeOption` is not an installer assertion: it turns true only
  after the exit node is approved in the admin console. Assert `AdvertiseRoutes` containing `0.0.0.0/0`
  in `tailscale debug prefs` and report `ExitNodeOption` as information.
- An early-exiting pipe consumer under `pipefail`: `apt-config dump | awk '/x/{print; exit}'` makes the
  producer die of SIGPIPE, `pipefail` returns 141 and `set -e` ends the install. Let the consumer read the
  whole stream (`{v=$2} END{print v}`) or guard the pipeline with `|| true`; a Bats test rejects
  `| awk … exit` in the installer tree.
- A second `tailscaled` is not isolated by `--statedir`: `--state` defaults to
  `/var/lib/tailscale/tailscaled.state`, so a test daemon loads the production node's identity. Run test
  daemons in a container with the binaries bind-mounted read-only, pass `--state` explicitly and gate on
  `BackendState == NeedsLogin` before any `up`.
