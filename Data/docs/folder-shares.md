# Folder WebDAV (DD-158, DD-159, DD-180, DD-181, DD-193)

The built-in folder sharing of Obhut generation 3: what it serves, how its accounts and policies work, its
limits and what it does not do. Shares are reached over Tailscale only; there is no internet side, no public
name and no certificate ([nesil-3.md](nesil-3.md), N3).

## Shares and accounts

- Shares are managed in Dosyalar → Paylaşımlar (**DD-267**): "Paylaşım ekle", or "Paylaş" on a folder in
  Sunucu klasörleri (`?yeni=<folder>`); a shared folder carries a mark and "Paylaşımı yönet"
  (`?paylasim=<id>`). Nothing is shared by default.
- Each of at most 32 non-overlapping folders under `SERVER_ROOT` has an opaque, stable 24-hex ID, the
  path `/s/<id>/`, and its own user name (3–32 characters, `[A-Za-z0-9][A-Za-z0-9._-]`, unique without
  regard to case) and password (8–256 characters, no `:` and no control character; typed or generated in
  the sheet, **DD-168**). The root, hidden folders and the trash (`.cop`) are never shared; a folder that
  contains or lies inside another share is refused.
- Every share has one policy: `enabled`, `permission` (`"ro"` or `"rw"`) and `expires` (Unix seconds, or
  `null` for no end). A share that is off keeps its account and can be switched on again without a new
  password. A new share starts on, read-only, for seven days.
- RW includes upload, overwrite, new folders, move, file copy and permanent deletion (WebDAV has no trash).
  Every explicit choice of RW needs its own acknowledgement.
- Passwords are never retrievable after saving. A blank password on an edit keeps the hash; an omitted
  path never rebinds the folder.

## The registry

- `SHARE_STATE_FILE` (`/etc/master-stack/webdav.json`, 0600 root) is the only source, schema 5. Any other
  schema, or a key this version does not write, fails closed ("Paylaşım kaydı desteklenmiyor"); there is no
  migration. Hashes are scrypt with a random salt; each folder's identity is its device, inode and birth
  time (statx), so a replaced folder is detected.
- `panel/master_shares.py` owns it: fixed `prepare`, `status`, `save`, `remove` and `guard` actions.
  Konsol's `POST /api/konsol/paylasim/kaydet` and `…/kaldir` run it as a transient worker with JSON on
  standard input, under `install.lock` and `paylasim.lock`; a pending settings change or an interrupted
  share change refuses a new one.
- A save accepts only `id`, `path`, `username`, `password`, `enabled`, `permission`, `days` and
  `ack_write`. `days` is 0 (no end), 1, 7 or 30 and counts from the save; omitted fields, the exact expiry
  included, are kept. `permission: "rw"` needs `ack_write: true` in the same request, even when the share
  is already RW. Switching a share on never renews an expired one.
- Every change writes a private `.pending` snapshot and the registry, then restarts WebDAV and waits for its
  anonymous 401; a failure restores the previous registry and restarts again. **Every share edit interrupts
  all running transfers**; the page says so. After an uncertain answer, reload the list before repeating a
  change.
- `master-share-network.timer` (every 30 s) finishes a change interrupted between the snapshot and the
  restart: it puts the snapshot back and restarts WebDAV. It waits while the installer, a settings change
  or a share change holds the locks; the installer's `prepare` does the same.
- `GET /api/konsol/paylasim` returns `host`, `items`, `max` and `limits`, never a hash, salt or folder
  identity. Each item adds to its policy `type`, `available` (the folder is still the one shared),
  `expired`, `active` (on, unexpired, the folder valid), `reason` (empty when active) and `url`
  (`http://<tailscale-ip>:SHARE_PORT/s/<id>/`). An address is not proof of reachability.

## The service

- `master-paylasim.service` runs `panel/master_webdav.py` as `DOWNLOADS_UID`/`DOWNLOADS_GID`, never as root
  (it refuses to start as root). It reads the registry as a systemd credential (`LoadCredential`); its
  command line holds only the credential's path and the port. No capabilities, system files read-only,
  `SERVER_ROOT` writable, the trash and `PRIVATE_STATE_ROOT` (`/var/lib`) inaccessible (**DD-225**),
  network to and from loopback only, a system-service syscall filter, private IPC, hidden foreign
  processes, 96 tasks and 512 MiB (page cache included); at most five automatic restarts in ten minutes.
- It listens on `127.0.0.1:SHARE_PORT` only. Caddy publishes it on the tailnet as
  `http://paylas.<domain>/s/<id>/` and, for clients without names (Infuse on Apple TV, **DD-98**),
  `http://<tailscale-ip>:SHARE_PORT/s/<id>/`. Caddy sets `X-Share-Client-IP` from the socket peer; the
  client's own `X-Forwarded-For` is never trusted.
- Per-folder isolation is enforced in the request handler, not by a separate OS sandbox per account. Root
  administrators and Konsol's users remain outside this boundary.

## The policy on the wire

- Every request authenticates against exactly one share (Basic authentication on `/s/<id>/`) and is checked
  against that share's policy, a cached login included. A share that is off answers 403 to every method
  before any password check. All methods, `OPTIONS` and unsupported ones included, need an unexpired share;
  every write method (`PUT`, `MKCOL`, `DELETE`, `MOVE`, file `COPY`) needs RW. Expiry is enforced on
  requests and on live transfer chunks, without opening Konsol.
- A folder moved or replaced on disk fails closed (410); edit the share's path to reconnect the same ID on
  purpose. Removing a share revokes the account, never the files.

## Limits (DD-180, DD-181, DD-188, DD-193)

- **Connections:** 64 at once and a 60 s idle timeout; Caddy keeps its upstream connections alive for 30 s.
  Beyond that the answer is 503 with `Retry-After`.
- **Password checks:** two at once; a request waits up to 200 ms for a slot and checks the login cache again
  first. Capacity exhaustion is 503 with `Retry-After`.
- **Bad credentials:** five within 60 s from one address (Caddy's client address) block it for 300 s (429
  with `Retry-After`). Per share, 100 bad credentials within an hour close that share for an hour to every
  address that has not logged in to it since the service started. A missing `Authorization` is the usual
  uncounted 401; an unknown account or a wrong share costs one scrypt check too, so timing does not reveal
  which part was wrong. The table holds 4,096 entries and fails closed when full. Blocks live in memory and
  reset on a restart (which only an administrator can cause).
- **Login cache (DD-181):** a successful login is remembered for 10 minutes (256 entries, keyed by share,
  stored hash and an HMAC of the exact `Authorization` value); a hit never bypasses the share's switch,
  permission or expiry. Concurrent requests with the same credentials share one verification for up to 2 s
  (**DD-193**).
- **Disk reserve:** `PUT` and `COPY` stop with 507 before the file system falls under min(5 GiB, 10 %)
  free and remove their temporary file (**DD-180**).

## Filesystem and protocol boundaries

- Paths are resolved from directory descriptors with `O_NOFOLLOW`. Symlinks, multiply linked regular
  files, special files, mounted sub-file-systems and hidden names are never served.
- `PUT` and `COPY` stage content in a hidden sibling without holding the global mutation lock; publishing
  it re-checks the share's policy and identity, the root and parents, the target and source versions and
  the request's preconditions under the lock, then syncs and renames. A concurrent change fails instead of
  being overwritten. A killed process may leave a hidden temporary file; it is never served.
- `DELETE` of a folder may complete partly when a child cannot be removed; it is not a transaction.
- **Supported:** `OPTIONS`, `GET`/`HEAD` (single byte ranges, ETags), `PROPFIND` with depth 0 or 1 (at most
  10,000 entries), `PUT` (fixed length or chunked, up to 64 GiB), `MKCOL`, `DELETE`, `MOVE` and file `COPY`,
  with the destination in the same share and host over `http`. **Not supported, and refused instead of
  faking success:** `LOCK`, `UNLOCK`, `PROPPATCH`, folder `COPY`, depth infinity. Full WebDAV conformance
  and Finder or Infuse interoperability are not certified by the protocol tests.

## The recipient's client

- The device must be on the tailnet. Use the address the share's card shows: protocol WebDAV over HTTP
  (not HTTPS), host the server's Tailscale IPv4 with port `SHARE_PORT` (61010), or `paylas.<domain>` on
  `CADDY_HTTP_PORT` (80), path `/s/<id>/`, and the share's user name and password.
- Plain HTTP is carried inside Tailscale's encrypted tunnel; do not weaken a client's security settings to
  make it work.

## Who can manage shares

Konsol is administrative: every tailnet device that reaches `panel.<domain>` manages every folder and share.
Never give recipients Konsol access. In the Tailscale ACL or grants, allow recipients only the WebDAV
port and restrict Konsol and SSH to administrators; review broader existing grants, as adding a narrow
allow removes none. Obhut changes no account policy.

## Verification

- `tests/test_shares.py`, `test_share_connections.py`, `test_webdav_connections.py`,
  `test_webdav_networks.py`, `test_stage3_webdav.py` and `test_stage3_share_paths.py` run real HTTP
  requests and descriptor boundaries on loopback; `tests/share-networks.bats` checks the client-address
  header and the recovery timer's wiring.
- Opt-in live check on a disposable host: `tests/shares-live.py prepare|verify <manifest>|cleanup
  <manifest>` (through the installed workers; it prints a private manifest path, never credentials).
- Commands are in [the test runbook](../tests/README.md); a described test is not a completed live run.
  Native clients need their own acceptance.
