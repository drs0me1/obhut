#!/usr/bin/env python3
"""The Git server (DD-301): Gitea as a fixed Quadlet unit beside the download service.

Its unit is written here from state.env and GIT_STATE_DIR/imaj (0600 root): the channel the image was
pulled from and the digest it is pinned to (`Pull=never`). The image is pulled when nothing is pinned or
GIT_IMAGE names another tag (a new build of Obhut moves it); it is never pulled otherwise. Gitea's data is
GIT_DATA_DIR (its /data), owned by the system account GIT_ACCOUNT, whose uid the image's own `git` user
takes. The web interface is published on 127.0.0.1:GIT_WEB_PORT only: Caddy opens it on the tailnet as
git.<domain> behind Konsol's device check, and the tunnel hub may dial it for agents (its built-in target).
Gitea keeps its own accounts.

A server without Gitea data gets a locked configuration (no install page, no self-registration, nothing
shown before sign-in); the operator creates the first account with Gitea's own command. Obhut never rewrites
an existing configuration; the image's own start writes the unit's GITEA__ settings into it.

  master_git.py --state STATE kur                         installer: account's folders, image, units, start
  master_git.py --state STATE baslat | durdur | yeniden-baslat   Konsol's workers: {"ok": true} or {"error"}

Python standard library only.
"""
import argparse
import json
import os
from pathlib import Path
import pwd
import re
import secrets
import sys

import master_indirme
import master_settings
from master_indirme import IndirmeError as GitError, require, run, DIGEST_RE, IMAGE_RE

CONTAINER_WEB_PORT = 3000


def name(env):
    value = env.get("GIT_UNIT", "")
    require(re.fullmatch(r"[a-z][a-z0-9-]{0,40}", value) is not None, "GIT_UNIT geçersiz; kurulumu yeniden çalıştırın.")
    return value


def service(env):
    return name(env) + ".service"


def channel(env):
    value = env.get("GIT_IMAGE", "")
    require(IMAGE_RE.fullmatch(value) is not None and "/" in value and ":" in value.rsplit("/", 1)[1],
            "GIT_IMAGE geçersiz (etiketli bir imaj olmalı); kurulumu yeniden çalıştırın.")
    return value


def pin_file(env):
    return Path(env["GIT_STATE_DIR"]) / "imaj"


def pinned(env):
    """repo@sha256:… the unit runs, or "" when nothing is pinned for the current channel."""
    try:
        kanal, _, image = pin_file(env).read_text(encoding="utf-8").strip().partition(" ")
    except FileNotFoundError:
        return ""
    repo, sep, digest = image.partition("@")
    require(bool(sep) and repo == master_indirme.repository(kanal) and DIGEST_RE.fullmatch(digest) is not None,
            "Git imaj kaydı geçersiz; kurulumu yeniden çalıştırın.")
    return image if kanal == channel(env) else ""


def account(env):
    """(uid, gid) of GIT_ACCOUNT, the owner of Gitea's data."""
    try:
        entry = pwd.getpwnam(env.get("GIT_ACCOUNT", ""))
    except KeyError as err:
        raise GitError("Git hesabı (%s) yok; kurulumu yeniden çalıştırın." % env.get("GIT_ACCOUNT", "")) from err
    require(entry.pw_uid not in (0, int(env.get("DOWNLOADS_UID", "-1"))), "Git hesabı başka bir hesapla aynı olamaz.")
    return entry.pw_uid, entry.pw_gid


def guard_row(env):
    """The container guard's input (master_container_network.services): its bridge and its one publication."""
    bridge = master_indirme.bridge(env, "GIT_BRIDGE")
    return {"app": name(env), "interface": bridge, "publications": [
        {"protocol": "tcp", "scope": "local", "host_ip": "127.0.0.1", "host_port": master_indirme.port(env, "GIT_WEB_PORT"),
         "port": CONTAINER_WEB_PORT}]}


def units(env):
    """{path: text} of the two Quadlet files."""
    image = pinned(env)
    require(bool(image), "Git imajı henüz indirilmedi; kurulumu yeniden çalıştırın.")
    unit, sbin, state = name(env), env["SBIN_DIR"], env["STATE_FILE_PATH"]
    uid, gid = account(env)
    row = guard_row(env)
    subnet = master_indirme.subnet(env, "GIT_SUBNET")
    folder = Path(env["KONTEYNER_BIRIM_DIR"])
    container = "\n".join([
        "# Obhut yazar (master_git.py); elle değiştirmeyin.",
        "[Unit]",
        "Description=Obhut Git sunucusu (Gitea)",
        "After=network-online.target master-firewall.service",
        "Wants=network-online.target master-firewall.service",
        'RequiresMountsFor="%s"' % env["GIT_DATA_DIR"],
        "",
        "[Container]",
        "ContainerName=" + unit,
        "Image=" + image,
        "Pull=never",
        "Network=%s.network" % unit,
        "LogDriver=journald",
        # The image runs its own sshd inside the container (no port is published): it keeps the default set.
        "DropCapability=SETFCAP",
        # The tunnel clients use the configured address (localhost:3000), git.<domain> its own name.
        "Environment=USER_UID=%d USER_GID=%d GITEA__server__PUBLIC_URL_DETECTION=auto" % (uid, gid),
        "PublishPort=127.0.0.1:%d:%d/tcp" % (row["publications"][0]["host_port"], CONTAINER_WEB_PORT),
        "Volume=%s:/data:rw" % env["GIT_DATA_DIR"],
        "PodmanArgs=--stop-timeout=20",
        "",
        "[Service]",
        "Restart=always",
        "RestartSec=10s",
        "TimeoutStartSec=300",
        "TimeoutStopSec=40",
        "ExecStartPre=/usr/bin/python3 %s/master_container_network.py --state %s --check" % (sbin, state),
        "",
        "[Install]",
        "WantedBy=multi-user.target",
        ""])
    network = "\n".join([
        "# Obhut yazar (master_git.py); elle değiştirmeyin.",
        "[Network]",
        "NetworkName=" + unit,
        "Driver=bridge",
        "Subnet=%s" % subnet,
        "PodmanArgs=--interface-name=" + row["interface"],
        ""])
    return {str(folder / (unit + ".container")): container, str(folder / (unit + ".network")): network}


def seed_config(env, uid, gid):
    """A locked configuration for a server without Gitea data; an existing one is the operator's."""
    conf = Path(env["GIT_DATA_DIR"]) / "gitea" / "conf"
    path = conf / "app.ini"
    if path.exists():
        return False
    for folder in (conf.parent, conf):
        folder.mkdir(mode=0o750, parents=True, exist_ok=True)
        os.chown(folder, uid, gid)
    text = "\n".join([
        "APP_NAME = Git",
        "RUN_MODE = prod",
        "",
        "[server]",
        "ROOT_URL = http://git.%s/" % env.get("LOCAL_DOMAIN", ""),
        "HTTP_PORT = %d" % CONTAINER_WEB_PORT,
        "DISABLE_SSH = true",
        "START_SSH_SERVER = false",
        "LFS_START_SERVER = true",
        "OFFLINE_MODE = true",
        "",
        "[database]",
        "DB_TYPE = sqlite3",
        "PATH = /data/gitea/gitea.db",
        "",
        "[repository]",
        "ROOT = /data/git/repositories",
        "",
        "[lfs]",
        "PATH = /data/git/lfs",
        "",
        "[security]",
        "INSTALL_LOCK = true",
        "SECRET_KEY = " + secrets.token_urlsafe(48),
        "",
        "[service]",
        "DISABLE_REGISTRATION = true",
        "REQUIRE_SIGNIN_VIEW = true",
        ""])
    master_settings.atomic(path, text, 0o640, (uid, gid))
    return True


def kur(env):
    """The installer's step; safe to repeat."""
    Path(env["GIT_STATE_DIR"]).mkdir(mode=0o700, parents=True, exist_ok=True)
    uid, gid = account(env)
    data = Path(env["GIT_DATA_DIR"])
    data.mkdir(mode=0o750, parents=True, exist_ok=True)
    os.chown(data, uid, gid)
    seed_config(env, uid, gid)
    if not pinned(env):
        image = master_indirme.pull({"INDIRME_IMAGE": channel(env)})
        master_settings.atomic(pin_file(env), "%s %s\n" % (channel(env), image), 0o600)
    changed = False
    for path, text in units(env).items():
        try:
            same = Path(path).read_text(encoding="utf-8") == text
        except FileNotFoundError:
            same = False
        if not same:
            master_settings.atomic(path, text, 0o644)
            changed = True
    if changed:
        run(["systemctl", "daemon-reload"])
    active = run(["systemctl", "is-active", "--quiet", service(env)], check=False)[0] == 0
    if changed or not active:
        run(["systemctl", "reset-failed", service(env)], check=False)
        run(["systemctl", "restart", service(env)], timeout=300)


def repositories(env):
    """How many repositories Gitea keeps (owner/name.git under its repository root, wikis not counted), or None."""
    root = Path(env["GIT_DATA_DIR"]) / "git" / "repositories"
    try:
        return sum(1 for owner in root.iterdir() if owner.is_dir() for repo in owner.iterdir()
                   if repo.is_dir() and repo.name.endswith(".git") and not repo.name.endswith(".wiki.git"))
    except OSError:
        return None


def view(env):
    """What Konsol's Git page reads; no command but systemctl."""
    _, out, _ = run(["systemctl", "show", "--no-pager", "-p", "ActiveState", "--value", service(env)], timeout=10, check=False)
    kanal = channel(env)
    return {"adres": "http://git." + env.get("LOCAL_DOMAIN", ""), "durum": out.strip() or "bilinmiyor",
            "imaj": pinned(env), "surum": kanal.rsplit(":", 1)[1], "depolar": repositories(env)}


WORKER_ACTIONS = ("baslat", "durdur", "yeniden-baslat")


def worker(env, action):
    if action == "durdur":
        run(["systemctl", "stop", service(env)], timeout=60)
    else:
        if action == "baslat":
            run(["systemctl", "reset-failed", service(env)], check=False)
        run(["systemctl", "start" if action == "baslat" else "restart", service(env)], timeout=300)
    return {"ok": True}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--state", default=os.environ.get("STATE_FILE", "/etc/master-stack/state.env"))
    parser.add_argument("action", choices=("kur",) + WORKER_ACTIONS)
    args = parser.parse_args()
    try:
        env = master_indirme.read_env(args.state)
        if args.action in WORKER_ACTIONS:
            print(json.dumps(worker(env, args.action), ensure_ascii=False))
        else:
            kur(env)
    except (GitError, master_settings.SettingsError, OSError, KeyError) as err:
        known = isinstance(err, (GitError, master_settings.SettingsError))
        message = str(err) if known else "Git sunucusu işlemi tamamlanamadı (%s)." % err.__class__.__name__
        if args.action in WORKER_ACTIONS:
            print(json.dumps({"error": message}, ensure_ascii=False))
        else:
            print("HATA: " + message, file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
