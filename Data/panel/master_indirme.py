#!/usr/bin/env python3
"""The download service (generation 3, DD-295): qBittorrent as one fixed Quadlet unit.

The base's first container (the Git server is the second, DD-301). Its unit is written here from state.env and two files
in INDIRME_STATE_DIR (0700 root): `imaj`, the digest the image is pinned to (DD-214: pulled once,
`Pull=never`, replaced only when the operator confirms an update), and `torrent-acik`, the marker
that publishes the torrent port (absent: the port is not published at all). systemd starts the
unit and Podman runs it; the container guard and the bind anchor apply as to any container of the
base (DD-224, DD-226).

The web interface is published on 127.0.0.1 only and Caddy opens it on the tailnet. qBittorrent
asks for no sign-in from its own bridge (its first start would otherwise print a temporary
password to the journal): the seeded configuration trusts INDIRME_SUBNET, which only the host
reaches. The tailnet is the gate, as for Konsol.

  master_indirme.py --state STATE kur        installer: folders, configuration, image, units, start
  master_indirme.py --state STATE guncelle   pull the channel, pin the new digest, restart (Konsol's job)
  master_indirme.py --state STATE baslat | durdur | yeniden-baslat | torrent-ac | torrent-kapat | denetle
      Konsol's workers: one JSON object on standard output ({"ok": true}, the update check, or {"error"}).

Python standard library only.
"""
import argparse
import ipaddress
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
import urllib.request

import master_container_binds
import master_settings

CONTAINER_WEB_PORT = 8080
PULL_SECONDS = 1800
DIGEST_RE = re.compile(r"sha256:[0-9a-f]{64}\Z")
IMAGE_RE = re.compile(r"[a-z0-9][a-z0-9._/-]{0,200}(:[A-Za-z0-9._-]{1,128})?\Z")
# A line of qBittorrent's log that may carry its temporary password never reaches Konsol.
SECRET_LINE_RE = re.compile(r"password|parola", re.I)
BASE_ENV = {"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C.UTF-8"}


class IndirmeError(Exception):
    pass


def require(ok, message):
    if not ok:
        raise IndirmeError(message)


def run(argv, timeout=60, check=True, env=None):
    """(returncode, stdout, last stderr line). A failed command's output is not copied into the error."""
    try:
        p = subprocess.run(argv, capture_output=True, text=True, timeout=timeout, env=dict(BASE_ENV, **(env or {})), stdin=subprocess.DEVNULL)
    except (OSError, subprocess.TimeoutExpired) as err:
        raise IndirmeError("Komut tamamlanamadı: " + Path(argv[0]).name) from err
    require(not check or p.returncode == 0, "Komut başarısız: " + " ".join(argv[:3]))
    lines = [l for l in p.stderr.splitlines() if l.strip()]
    return p.returncode, p.stdout, lines[-1] if lines else ""


def port(env, key):
    value = env.get(key, "")
    require(value.isdigit() and 0 < int(value) < 65536, "%s geçersiz; kurulumu yeniden çalıştırın." % key)
    return int(value)


def name(env):
    value = env.get("INDIRME_UNIT", "")
    require(re.fullmatch(r"[a-z][a-z0-9-]{0,40}", value) is not None, "INDIRME_UNIT geçersiz; kurulumu yeniden çalıştırın.")
    return value


def service(env):
    return name(env) + ".service"


def state_dir(env):
    return Path(env["INDIRME_STATE_DIR"])


def channel(env):
    """The image tag the service follows (a registry reference with its tag)."""
    value = env.get("INDIRME_IMAGE", "")
    require(IMAGE_RE.fullmatch(value) is not None and "/" in value, "INDIRME_IMAGE geçersiz; kurulumu yeniden çalıştırın.")
    return value


def repository(reference):
    """The reference without its @digest and without a :tag after the last '/'."""
    repo = reference.split("@", 1)[0]
    head, sep, last = repo.rpartition("/")
    return head + sep + last.split(":", 1)[0]


def pinned(env):
    """repo@sha256:… the unit runs, or "" before the first pull."""
    try:
        value = (state_dir(env) / "imaj").read_text(encoding="utf-8").strip()
    except FileNotFoundError:
        return ""
    repo, sep, digest = value.partition("@")
    require(bool(sep) and repo == repository(channel(env)) and DIGEST_RE.fullmatch(digest) is not None,
            "Sabitlenmiş imaj kaydı geçersiz; kurulumu yeniden çalıştırın.")
    return value


def torrent_marker(env):
    return state_dir(env) / "torrent-acik"


def torrent_open(env):
    return torrent_marker(env).exists()


def subnet(env, key="INDIRME_SUBNET"):
    try:
        net = ipaddress.IPv4Network(env.get(key, ""), strict=True)
    except ValueError as err:
        raise IndirmeError("%s geçersiz; kurulumu yeniden çalıştırın." % key) from err
    require(net.is_private and 16 <= net.prefixlen <= 28, "%s özel bir IPv4 ağı olmalı." % key)
    return net


def bridge(env, key="INDIRME_BRIDGE"):
    value = env.get(key, "")
    require(re.fullmatch(r"[a-z][a-z0-9-]{1,14}", value) is not None and value.startswith(env.get("KONTEYNER_BRIDGE_PREFIX", "\0")),
            "%s geçersiz; kurulumu yeniden çalıştırın." % key)
    return value


def publications(env):
    """What the unit publishes, in the container guard's shape: the web interface on loopback and, while the
    marker exists, the torrent port (TCP and UDP) on the WAN IPv4 address, the one publication the guard
    lets in from the internet (DD-217)."""
    rows = [{"protocol": "tcp", "scope": "local", "host_ip": "127.0.0.1", "host_port": port(env, "INDIRME_WEB_PORT"),
             "port": CONTAINER_WEB_PORT}]
    if torrent_open(env):
        torrent = port(env, "INDIRME_TORRENT_PORT")
        # shortcut: the address is state.env's, so a server whose WAN address changes keeps the port closed
        # (the guard permits no other address) until the installer runs again; follow the address if that happens.
        try:
            wan = ipaddress.IPv4Address(env.get("WAN_IPV4", ""))
        except ValueError as err:
            raise IndirmeError("Sunucunun internet adresi (IPv4) bilinmiyor; torrent portu açılamaz.") from err
        require(not (wan.is_unspecified or wan.is_loopback or wan.is_multicast or wan.is_link_local),
                "Sunucunun internet adresi (IPv4) bilinmiyor; torrent portu açılamaz.")
        rows += [{"protocol": proto, "scope": "internet", "host_ip": str(wan), "host_port": torrent, "port": torrent}
                 for proto in ("tcp", "udp")]
    return rows


def guard_row(env):
    """The container guard's input (master_container_network.services)."""
    return {"app": name(env), "interface": bridge(env), "publications": publications(env)}


def units(env):
    """{path: text} of the two Quadlet files, from state.env and the files in INDIRME_STATE_DIR."""
    image = pinned(env)
    require(bool(image), "İmaj henüz indirilmedi; kurulumu yeniden çalıştırın.")
    unit, downloads, sbin, state = name(env), env["DOWNLOADS_PATH"], env["SBIN_DIR"], env["STATE_FILE_PATH"]
    master_container_binds.checked_source(env, downloads)
    anchor = master_container_binds.anchor_path(env, unit, 0, downloads)
    torrent = port(env, "INDIRME_TORRENT_PORT")
    publish = []
    for pub in publications(env):
        host = "%s:%d" % (pub["host_ip"], pub["host_port"]) if pub["host_ip"] else str(pub["host_port"])
        publish.append("PublishPort=%s:%d/%s" % (host, pub["port"], pub["protocol"]))
    folder = Path(env["KONTEYNER_BIRIM_DIR"])
    container = "\n".join([
        "# Obhut yazar (master_indirme.py); elle değiştirmeyin.",
        "[Unit]",
        "Description=Obhut indirme servisi (qBittorrent)",
        "After=network-online.target master-firewall.service",
        "Wants=network-online.target master-firewall.service",
        'RequiresMountsFor="%s"' % downloads,
        "",
        "[Container]",
        "ContainerName=" + unit,
        "Image=" + image,
        "Pull=never",
        "Network=%s.network" % unit,
        "LogDriver=journald",
        "DropCapability=NET_BIND_SERVICE SETFCAP SYS_CHROOT",
        "Environment=PUID=%s PGID=%s WEBUI_PORT=%d TORRENTING_PORT=%d" % (
            env["DOWNLOADS_UID"], env["DOWNLOADS_GID"], CONTAINER_WEB_PORT, torrent),
        *publish,
        "Volume=%s:/config:rw" % env["INDIRME_CONFIG_DIR"],
        "Volume=%s:/downloads:rw" % anchor,
        "PodmanArgs=--stop-timeout=10",
        "",
        "[Service]",
        "Restart=always",
        "RestartSec=10s",
        "TimeoutStartSec=180",
        "TimeoutStopSec=25",
        'ExecStartPre=/usr/bin/python3 %s/master_container_network.py --state %s --check' % (sbin, state),
        'ExecStartPre=/usr/bin/python3 %s/master_container_binds.py --state %s bagla %s "%s"' % (sbin, state, unit, downloads),
        "ExecStopPost=-/usr/bin/python3 %s/master_container_binds.py --state %s birak %s" % (sbin, state, unit),
        "",
        "[Install]",
        "WantedBy=multi-user.target",
        ""])
    network = "\n".join([
        "# Obhut yazar (master_indirme.py); elle değiştirmeyin.",
        "[Network]",
        "NetworkName=" + unit,
        "Driver=bridge",
        "Subnet=%s" % subnet(env),
        "PodmanArgs=--interface-name=" + bridge(env),
        ""])
    return {str(folder / (unit + ".container")): container, str(folder / (unit + ".network")): network}


def seed_config(env):
    """qBittorrent's configuration, only when it has none: downloads go to /downloads, the torrent port is
    the published one and its own bridge needs no sign-in. An existing file is the operator's."""
    root = Path(env["INDIRME_CONFIG_DIR"])
    owner = (int(env["DOWNLOADS_UID"]), int(env["DOWNLOADS_GID"]))
    for folder in (root, root / "qBittorrent"):
        folder.mkdir(mode=0o750, parents=True, exist_ok=True)
        os.chown(folder, *owner)
    path = root / "qBittorrent" / "qBittorrent.conf"
    if path.exists():
        return
    text = "\n".join([
        "[BitTorrent]",
        "Session\\DefaultSavePath=/downloads",
        "Session\\Port=%d" % port(env, "INDIRME_TORRENT_PORT"),
        "",
        "[LegalNotice]",
        "Accepted=true",
        "",
        "[Network]",
        "PortForwardingEnabled=false",
        "",
        "[Preferences]",
        "WebUI\\AuthSubnetWhitelistEnabled=true",
        "WebUI\\AuthSubnetWhitelist=%s" % subnet(env),
        "WebUI\\LocalHostAuth=false",
        ""])
    master_settings.atomic(path, text, 0o640, owner)


def write_units(env, files=None):
    """Writes the unit files (the download service's, or files: {path: text}); True when one changed (systemd
    then reads them again)."""
    changed = False
    for path, text in (files or units(env)).items():
        try:
            same = Path(path).read_text(encoding="utf-8") == text
        except FileNotFoundError:
            same = False
        if not same:
            master_settings.atomic(path, text, 0o644)
            changed = True
    if changed:
        run(["systemctl", "daemon-reload"])
    return changed


def pull(env):
    """Pulls the channel and returns repo@sha256:… of what it is now."""
    reference = channel(env)
    run(["podman", "pull", "--quiet", reference], timeout=PULL_SECONDS)
    _, out, _ = run(["podman", "image", "inspect", reference])
    try:
        digests = json.loads(out)[0].get("RepoDigests") or []
    except (ValueError, IndexError, AttributeError, TypeError) as err:
        raise IndirmeError("İmaj okunamadı.") from err
    prefix = repository(reference) + "@sha256:"
    found = [d for d in digests if isinstance(d, str) and d.startswith(prefix) and DIGEST_RE.fullmatch(d.partition("@")[2])]
    require(bool(found), "İmaj sabit bir özete çözümlenemedi.")
    return found[0]


def pin(env, image):
    state_dir(env).mkdir(mode=0o700, parents=True, exist_ok=True)
    master_settings.atomic(state_dir(env) / "imaj", image + "\n", 0o600)


def restart(env, name=None, timeout=240):
    name = name or service(env)
    run(["systemctl", "reset-failed", name], check=False)
    run(["systemctl", "restart", name], timeout=timeout)


def kur(env):
    """The installer's step; safe to repeat. The image is pulled only when none is pinned."""
    state_dir(env).mkdir(mode=0o700, parents=True, exist_ok=True)
    seed_config(env)
    if not pinned(env):
        pin(env, pull(env))
    changed = write_units(env)
    active = run(["systemctl", "is-active", "--quiet", service(env)], check=False)[0] == 0
    if changed or not active:
        restart(env)


def torrent(env, on):
    """Opens or closes the torrent port: the marker, then the guard (master-firewall applies it under its own
    lock), then the unit, which checks the guard before it starts. A failure puts the marker and the guard back."""
    if on == torrent_open(env):
        return
    def mark(value):
        torrent_marker(env).touch(mode=0o600) if value else torrent_marker(env).unlink(missing_ok=True)
    firewall, state = [env["SBIN_DIR"] + "/master-firewall"], {"STATE_FILE": env["STATE_FILE_PATH"]}
    mark(on)
    try:
        publications(env)
        run(firewall, timeout=60, env=state)
        if write_units(env):
            restart(env)
    except (IndirmeError, master_settings.SettingsError, OSError):
        mark(not on)
        run(firewall, timeout=60, check=False, env=state)
        if write_units(env):
            run(["systemctl", "restart", service(env)], timeout=240, check=False)
        raise


def update_status(env, arch, timeout=30):
    """DD-214: is there a newer build on the channel? Reads manifests only, downloads no layer.
    {"durum": guncel|yeni|denetlenemedi, "hata"}. A multi-arch index is compared by this host's platform
    manifest digest. Never raises for a registry that cannot be reached."""
    reference = channel(env)
    rc, out, _ = run(["podman", "image", "inspect", pinned(env)], check=False)
    try:
        # An image pulled from a multi-arch tag carries the index digest and its platform's: either is "this one".
        local = {str(d).partition("@")[2] for d in json.loads(out)[0].get("RepoDigests") or []} if rc == 0 else set()
    except (ValueError, IndexError, KeyError, AttributeError, TypeError):
        local = set()
    if not local:
        return {"durum": "denetlenemedi", "hata": "Kurulu imaj okunamadı."}
    rc, out, message = run(["podman", "manifest", "inspect", reference], timeout=timeout, check=False)
    try:
        remote = json.loads(out) if rc == 0 else None
    except ValueError:
        remote = None
    if not isinstance(remote, dict) or not isinstance(remote.get("manifests"), list):
        return {"durum": "denetlenemedi", "hata": "Kayıt defterine ulaşılamadı" + (": " + message if message else ".")}
    digests = [m.get("digest") for m in remote["manifests"] if isinstance(m, dict) and isinstance(m.get("platform"), dict)
               and m["platform"].get("architecture") == arch and m["platform"].get("os", "linux") == "linux"
               and DIGEST_RE.fullmatch(str(m.get("digest", "")))]
    if not digests:
        return {"durum": "denetlenemedi", "hata": "Kanalda bu sunucunun mimarisi (%s) için imaj yok." % arch}
    return {"durum": "guncel" if digests[0] in local else "yeni", "hata": ""}


def guncelle(env):
    """Konsol's job: the channel's image now, pinned; the unit restarts only when the digest changed, and
    the previous image is then removed."""
    report = state_dir(env) / "guncelleme.json"
    def save(durum, mesaj=""):
        master_settings.save_json(report, {"durum": durum, "mesaj": mesaj, "bitis": None if durum == "calisiyor" else int(time.time())})
    save("calisiyor")
    try:
        old, new = pinned(env), pull(env)
        if new != old:
            pin(env, new)
            write_units(env)
            restart(env)
            if old:
                run(["podman", "image", "rm", old], check=False)
        save("tamam", "İmaj güncellendi." if new != old else "İmaj zaten güncel.")
    except (IndirmeError, master_settings.SettingsError, OSError) as err:
        save("hata", str(err) if isinstance(err, (IndirmeError, master_settings.SettingsError)) else "Güncelleme tamamlanamadı.")
        raise


def view(env):
    """What Konsol's İndirme page reads; no command but systemctl, nothing from the registry."""
    _, out, _ = run(["systemctl", "show", "--no-pager", "-p", "ActiveState", "--value", service(env)], timeout=10, check=False)
    try:
        report = master_settings.read_json(state_dir(env) / "guncelleme.json", None)
    except master_settings.SettingsError:
        report = None
    if not (isinstance(report, dict) and report.get("durum") in ("calisiyor", "tamam", "hata") and isinstance(report.get("mesaj"), str)
            and (report.get("bitis") is None or isinstance(report.get("bitis"), int))):
        report = None
    return {"adres": "http://indir." + env.get("LOCAL_DOMAIN", ""), "durum": out.strip() or "bilinmiyor", "imaj": pinned(env),
            "kanal": channel(env), "torrent": {"acik": torrent_open(env), "port": port(env, "INDIRME_TORRENT_PORT")},
            "guncelleme": report and {k: report[k] for k in ("durum", "mesaj", "bitis")}}


CGROUP_ROOT = Path("/sys/fs/cgroup")
TRANSFER_KEYS = ("dl_info_speed", "up_info_speed", "dl_info_data", "up_info_data")


def usage_sample(env):
    """The service's counters straight from the kernel, or None when they cannot be read. Not `podman stats`: it
    enters the container's network namespace, which Konsol's backend may not (RestrictNamespaces). CPU and memory
    are the unit's cgroup (memory: `anon`, the processes' own memory without the page cache of the downloads)."""
    try:
        _, out, _ = run(["systemctl", "show", "--no-pager", "-p", "ControlGroup", "--value", service(env)], timeout=10, check=False)
        group = out.strip()
        require(group.startswith("/") and ".." not in group, "cgroup yok")
        cg = CGROUP_ROOT / group.lstrip("/")
        cpu = dict(l.split() for l in (cg / "cpu.stat").read_text().splitlines())
        mem = dict(l.split() for l in (cg / "memory.stat").read_text().splitlines())
        return {"cpu": int(cpu["usage_usec"]) * 1000, "at": time.monotonic_ns(), "mem": int(mem["anon"])}
    except (IndirmeError, OSError, ValueError, KeyError):
        return None


def transfer(env):
    """qBittorrent's own figures, the ones its status bar shows: the speeds and what this session downloaded and
    uploaded; None when its interface does not answer. Asked on 127.0.0.1 as Caddy asks it: the bridge's subnet
    needs no login (seed). The Host header has no port: qBittorrent answers 401 when it names a port other than its
    own inside the container."""
    url = "http://127.0.0.1:%d/api/v2/transfer/info" % port(env, "INDIRME_WEB_PORT")
    request = urllib.request.Request(url, headers={"Host": "127.0.0.1"})
    try:
        with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(request, timeout=2) as reply:
            data = json.loads(reply.read(65536))
        return {k: int(data[k]) for k in TRANSFER_KEYS}
    except (OSError, ValueError, KeyError, TypeError):
        return None


def usage(previous, current, cores, moved=None):
    """Konsol's figures: CPU as a share of the whole server from two samples (None on the first one and after a
    restart), memory, and qBittorrent's speeds and session totals (moved, from transfer(); None when unread)."""
    moved = moved or {}
    out = {"islemci": None, "bellek": current["mem"], "alinan": moved.get("dl_info_data"),
           "gonderilen": moved.get("up_info_data"), "indirme_hizi": moved.get("dl_info_speed"),
           "yukleme_hizi": moved.get("up_info_speed")}
    if previous and current["at"] > previous["at"] and current["cpu"] >= previous["cpu"]:
        out["islemci"] = round((current["cpu"] - previous["cpu"]) * 100 / (current["at"] - previous["at"]) / max(cores, 1), 1)
    return out


def worker(env, action):
    """A Konsol action; the reply object."""
    if action == "denetle":
        machine = os.uname().machine
        return update_status(env, {"x86_64": "amd64", "aarch64": "arm64"}.get(machine, machine))
    if action.startswith("torrent-"):
        torrent(env, action == "torrent-ac")
    elif action == "durdur":
        run(["systemctl", "stop", service(env)], timeout=60)
    else:
        if action == "baslat":
            run(["systemctl", "reset-failed", service(env)], check=False)
        run(["systemctl", "start" if action == "baslat" else "restart", service(env)], timeout=240)
    return {"ok": True}


WORKER_ACTIONS = ("baslat", "durdur", "yeniden-baslat", "torrent-ac", "torrent-kapat", "denetle")


def log_lines(text, limit):
    """The journal's last lines for Konsol, without any that may carry a password."""
    lines = [l for l in text.splitlines() if not SECRET_LINE_RE.search(l)]
    return {"satirlar": lines[-limit:], "kesik": len(lines) > limit}


def read_env(state):
    env = master_settings.env_read(state)
    env["STATE_FILE_PATH"] = str(state)
    return env


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--state", default=os.environ.get("STATE_FILE", "/etc/master-stack/state.env"))
    parser.add_argument("action", choices=("kur", "guncelle") + WORKER_ACTIONS)
    args = parser.parse_args()
    try:
        env = read_env(args.state)
        if args.action in WORKER_ACTIONS:
            print(json.dumps(worker(env, args.action), ensure_ascii=False))
        else:
            {"kur": kur, "guncelle": guncelle}[args.action](env)
    except (IndirmeError, master_settings.SettingsError, master_container_binds.BindError, OSError, KeyError) as err:
        known = isinstance(err, (IndirmeError, master_settings.SettingsError, master_container_binds.BindError))
        message = str(err) if known else "İndirme servisi işlemi tamamlanamadı (%s)." % err.__class__.__name__
        if args.action in WORKER_ACTIONS:
            print(json.dumps({"error": message}, ensure_ascii=False))
        else:
            print("HATA: " + message, file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
