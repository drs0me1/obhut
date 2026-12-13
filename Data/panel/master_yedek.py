#!/usr/bin/env python3
"""Obhut's backup and restore (DD-306): what a rebuilt server needs to work as this one did.

One file, encrypted with a passphrase (gpg, AES-256) over a zstd-compressed tar:

  manifest.json      format, Obhut generation/build, local domain, public name, Gitea channel and digest,
                     repository, agent and rule counts, WireGuard networks that are open
  ayarlar/           config.env (local domain, time zone, public name), ayarlar.json (Konsol's settings)
  wireguard/         WG_CONF_DIR whole: the networks file, keys, device profiles, the stopped marker
  tunel/             the tunnel hub's state.json and tls/ (agents pin its certificate)
  git/imaj           Gitea's pinned image
  git/veri/          GIT_DATA_DIR whole but Gitea's tmp, log and sessions (its database holds the accounts,
                     tokens and OAuth applications, conf/app.ini the keys they need); Gitea is stopped while it is read
  paylasim/          the folder shares' registry (addresses, accounts, scrypt hashes, policies)
  indirme/           the download service's pinned image and qBittorrent's settings (QBIT_FILES)

Not in it: downloads, qBittorrent's torrent list, logs and GeoIP file, Tailscale's identity, state.env (the
installer writes it again). A share's folder is made again, empty, where it was and the share bound to it. Restore runs on a clean install with the same local domain only; it places the
files, and the caller (obhut) re-runs the installer, which applies them, and then checks the result.

`sudo obhut yedek`, `sudo obhut geri-yukle DOSYA` and `sudo obhut yedek-denetle` call it (master_obhut.py);
Konsol's Sistem → Yedek starts `master_yedek.py --state STATE al PAROLA_DOSYASI` as YEDEK_UNIT, which reads and
removes the passphrase file first and writes its progress to YEDEK_DIR/.durum.json. Each backup has its
SHA-256 beside it (NAME.sha256, `shasum -c` format), so a listing never hashes.

Python standard library, gpg and zstd.
"""
import argparse
import contextlib
import datetime
import fcntl
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import signal
import sqlite3
import subprocess
import sys
import tarfile
import tempfile
import time

import master_git
import master_indirme
import master_settings
import master_shares
from master_indirme import IndirmeError as YedekError, require, run

FORMAT = 1
NAME_PREFIX = "obhut-yedek-"
SUFFIX = ".tar.zst.gpg"
GIT_SKIP = ("gitea/tmp", "gitea/log", "gitea/sessions")
MIN_PASSPHRASE = 12
MAX_PASSPHRASE = 1024
JOB_FILE = ".durum.json"
# qBittorrent's settings, under INDIRME_CONFIG_DIR/qBittorrent; not BT_backup (the torrents), logs or GeoDB.
QBIT_FILES = ("qBittorrent.conf", "qBittorrent-data.conf", "categories.json", "watched_folders.json",
              "web_clientdata.json", "rss/feeds.json", "rss/download_rules.json")


# -- the pieces
def tunnel_dir(env):
    """The hub's state folder (systemd keeps a DynamicUser's under /var/lib/private behind a link)."""
    return Path("/var/lib") / env["TUNEL_UNIT"]


def open_networks(env):
    """WireGuard networks whose unit is enabled (open); a restore enables the same ones."""
    nets = []
    try:
        lines = Path(env["WG_NETWORKS_FILE"]).read_text(encoding="utf-8").splitlines()
    except FileNotFoundError:
        return nets
    for line in lines:
        iface = line.split("\t", 1)[0]
        if iface.startswith("wg") and iface[2:].isdigit() and len(iface) == 3:
            if run(["systemctl", "is-enabled", "--quiet", "wg-quick@%s.service" % iface], check=False)[0] == 0:
                nets.append(iface)
    return nets


def hub_counts(path):
    try:
        state = json.loads(Path(path).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {"ajanlar": 0, "kurallar": 0}
    return {"ajanlar": len(state.get("agents") or []), "kurallar": len(state.get("rules") or [])}


def share_count(env):
    try:
        return len(master_shares.load(env["SHARE_STATE_FILE"])["items"])
    except FileNotFoundError:
        return 0


def gitea_counts(db):
    """{"kullanicilar", "tokenlar"} in Gitea's database, {} when it cannot be read."""
    try:
        conn = sqlite3.connect("file:%s?mode=ro" % db, uri=True)
        try:
            return {"kullanicilar": conn.execute("SELECT COUNT(*) FROM user").fetchone()[0],
                    "tokenlar": conn.execute("SELECT COUNT(*) FROM access_token").fetchone()[0]}
        finally:
            conn.close()
    except sqlite3.Error:
        return {}


def optional_parts(env):
    """(source, name in the archive): files that are left out when they do not exist."""
    qbit = Path(env["INDIRME_CONFIG_DIR"]) / "qBittorrent"
    return ([(env["SHARE_STATE_FILE"], "paylasim/webdav.json"),
             (master_indirme.state_dir(env) / "imaj", "indirme/imaj")]
            + [(qbit / name, "indirme/qBittorrent/" + name) for name in QBIT_FILES])


def manifest(env):
    config = master_indirme.read_env(env["CONFIG_FILE"]) if Path(env["CONFIG_FILE"]).exists() else {}
    return {
        "bicim": FORMAT,
        "olusturma": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"),
        "obhut": {"nesil": env.get("OBHUT_NESIL", ""), "surum": env.get("OBHUT_SURUM", ""), "yapi": env.get("V2_VERSION", "")},
        "alan_adi": env.get("LOCAL_DOMAIN", ""),
        "genel_ad": config.get("GENEL_AD", ""),
        "git": dict({"kanal": master_git.channel(env), "imaj": master_git.pinned(env), "depolar": master_git.repositories(env) or 0},
                    **gitea_counts(Path(env["GIT_DATA_DIR"]) / "gitea" / "gitea.db")),
        "paylasim": share_count(env),
        "indirme": {"kanal": master_indirme.channel(env), "imaj": master_indirme.pinned(env)},
        "tunel": hub_counts(tunnel_dir(env) / "state.json"),
        "wireguard": {"acik": open_networks(env), "durduruldu": Path(env["WG_STOPPED_FILE"]).exists()},
    }


def git_filter(info):
    rel = info.name.split("/", 2)[2] if info.name.count("/") >= 2 else ""
    if any(rel == skip or rel.startswith(skip + "/") for skip in GIT_SKIP):
        return None
    info.uid = info.gid = 0
    info.uname = info.gname = ""
    return info


def plain(info):
    info.uid = info.gid = 0
    info.uname = info.gname = ""
    return info


# -- encryption: gpg reads the passphrase from a pipe, never from the command line
def gpg_argv(mode, fd):
    base = ["gpg", "--batch", "--quiet", "--yes", "--no-symkey-cache", "--pinentry-mode", "loopback",
            "--passphrase-fd", str(fd)]
    if mode == "sifrele":
        return base + ["--symmetric", "--cipher-algo", "AES256", "--compress-algo", "none"]
    return base + ["--decrypt"]


@contextlib.contextmanager
def passphrase_pipe(passphrase):
    r, w = os.pipe()
    os.write(w, passphrase.encode("utf-8") + b"\n")
    os.close(w)
    try:
        yield r
    finally:
        os.close(r)


@contextlib.contextmanager
def gpg_home():
    """A throwaway home: root's own keyring is never touched; its agent is stopped afterwards."""
    home = tempfile.mkdtemp(prefix="obhut-gpg-")
    try:
        yield dict(os.environ, GNUPGHOME=home)
    finally:
        with contextlib.suppress(OSError):
            subprocess.run(["gpgconf", "--kill", "all"], env=dict(os.environ, GNUPGHOME=home),
                           capture_output=True, check=False)
        shutil.rmtree(home, ignore_errors=True)


@contextlib.contextmanager
def install_lock(env):
    with open(Path(env["RUNTIME_DIR"]) / "install.lock", "a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise YedekError("Kurulum ya da başka bir işlem sürüyor; biraz sonra yeniden deneyin.") from None
        require(not Path(env["SETTINGS_PENDING_FILE"]).exists(),
                "Konsol'da onay bekleyen bir ayar değişikliği var; önce onaylayın ya da geri alın.")
        yield


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for block in iter(lambda: fh.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()


# -- backup
def passphrase_problem(passphrase):
    """Why a passphrase is refused, or "". gpg reads one line: no control characters; UTF-8 only."""
    if not MIN_PASSPHRASE <= len(passphrase) <= MAX_PASSPHRASE:
        return "Parola en az %d karakter olmalı." % MIN_PASSPHRASE
    if any(ord(c) < 32 or ord(c) == 127 or 0xD800 <= ord(c) <= 0xDFFF for c in passphrase):
        return "Parola satır sonu ya da denetim karakteri içeremez."
    return ""


@contextlib.contextmanager
def hangup_raises():
    """A dropped SSH session (SIGHUP) or a stop (SIGTERM) unwinds like Ctrl-C, so Gitea is started again."""
    def stop(signum, frame):
        raise YedekError("Yedek yarıda kesildi (sinyal %d)." % signum)
    old = {sig: signal.signal(sig, stop) for sig in (signal.SIGHUP, signal.SIGTERM)}
    try:
        yield
    finally:
        for sig, handler in old.items():
            signal.signal(sig, handler)


def yedek(env, passphrase, step=lambda text: None):
    """Writes the backup; returns (path, size, sha256). Gitea is stopped only while its data is read."""
    problem = passphrase_problem(passphrase)
    require(not problem, problem)
    folder = Path(env["YEDEK_DIR"])
    for src in (env["CONFIG_FILE"], env["WG_CONF_DIR"], tunnel_dir(env) / "state.json", tunnel_dir(env) / "tls",
                master_git.pin_file(env), Path(env["GIT_DATA_DIR"]) / "gitea"):
        require(Path(src).exists(), "%s yok; yedek eksik olurdu. Önce: sudo obhut onar" % src)
    with install_lock(env), hangup_raises():
        folder.mkdir(mode=0o700, parents=True, exist_ok=True)
        os.chmod(folder, 0o700)
        for stale in folder.glob(".yaziliyor-*"):  # an earlier run that was killed; the lock says none runs now
            stale.unlink()
        step("Ayarlar, WireGuard ve tünel merkezi okunuyor")
        info = manifest(env)
        stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M")
        target = folder / ("%s%s-%s%s" % (NAME_PREFIX, stamp, info["obhut"]["surum"] or "x", SUFFIX))
        fd, tmp = tempfile.mkstemp(dir=folder, prefix=".yaziliyor-")
        os.close(fd)
        try:
            write_archive(env, info, passphrase, tmp, step)
            os.chmod(tmp, 0o600)
            os.replace(tmp, target)
        except BaseException:
            with contextlib.suppress(OSError):
                os.unlink(tmp)
            raise
        step("SHA-256 hesaplanıyor")
        digest = sha256(target)
        write_private(digest_file(target), "%s  %s\n" % (digest, target.name))
        prune(folder, int(env["YEDEK_TUT"]), target)
    return target, target.stat().st_size, digest


def write_archive(env, info, passphrase, out, step=lambda text: None):
    git_unit = master_git.service(env)
    with gpg_home() as genv, passphrase_pipe(passphrase) as pfd, open(out, "wb") as sink:
        gpg = subprocess.Popen(gpg_argv("sifrele", pfd), stdin=subprocess.PIPE, stdout=sink, env=genv,
                               pass_fds=(pfd,), stderr=subprocess.PIPE)
        zst = subprocess.Popen(["zstd", "-q", "-T0", "-3", "-c"], stdin=subprocess.PIPE, stdout=gpg.stdin)
        gpg.stdin.close()  # zstd holds the pipe now
        was_active = False
        try:
            with tarfile.open(fileobj=zst.stdin, mode="w|", format=tarfile.PAX_FORMAT) as tar:
                data = json.dumps(info, ensure_ascii=False, indent=2).encode("utf-8")
                entry = tarfile.TarInfo("manifest.json")
                entry.size, entry.mode, entry.mtime = len(data), 0o600, int(datetime.datetime.now().timestamp())
                tar.addfile(entry, io.BytesIO(data))
                for src, arc in ((env["CONFIG_FILE"], "ayarlar/config.env"), (env["SETTINGS_FILE"], "ayarlar/ayarlar.json"),
                                 (env["WG_CONF_DIR"], "wireguard"), (tunnel_dir(env) / "state.json", "tunel/state.json"),
                                 (tunnel_dir(env) / "tls", "tunel/tls"), (master_git.pin_file(env), "git/imaj")):
                    if Path(src).exists():  # only ayarlar.json may be missing; yedek() checked the rest
                        tar.add(os.path.realpath(src), arcname=arc, filter=plain)
                for src, arc in optional_parts(env):
                    if os.path.isfile(src) and not os.path.islink(src):
                        tar.add(src, arcname=arc, filter=plain)
                was_active = run(["systemctl", "is-active", "--quiet", git_unit], check=False)[0] == 0
                step("Git verisi okunuyor (Git sunucusu duruyor)")
                if was_active:
                    run(["systemctl", "stop", git_unit], timeout=120)
                tar.add(env["GIT_DATA_DIR"], arcname="git/veri", filter=git_filter)
        except BrokenPipeError:
            pass  # zstd or gpg stopped early: their exit codes below say which
        finally:
            if was_active:
                step("Git sunucusu yeniden başlatılıyor")
            started = not was_active or run(["systemctl", "start", git_unit], timeout=300, check=False)[0] == 0
            with contextlib.suppress(OSError):
                zst.stdin.close()
            zrc = zst.wait()
            err = gpg.stderr.read().decode("utf-8", "replace").strip()
            gpg.stderr.close()
            grc = gpg.wait()
        require(started, "Git sunucusu yeniden başlatılamadı: systemctl start %s" % git_unit)
        require(grc == 0, "gpg yedeği şifreleyemedi%s." % (": " + err.splitlines()[-1] if err else ""))
        require(zrc == 0, "zstd yedeği sıkıştıramadı.")


def digest_file(path):
    return path.with_name(path.name + ".sha256")


def write_private(path, text):
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=".yaziliyor-")
    with os.fdopen(fd, "w", encoding="utf-8") as fh:
        fh.write(text)
        fh.flush()
        os.fsync(fh.fileno())
    os.replace(tmp, path)


def found(folder):
    """The backups in the folder, oldest first: regular files named as yedek() names them."""
    return sorted((p for p in folder.glob(NAME_PREFIX + "*" + SUFFIX) if p.is_file() and not p.is_symlink()),
                  key=lambda p: p.stat().st_mtime)


def prune(folder, keep, newest):
    for old in found(folder)[:-max(keep, 1)]:
        if old != newest:
            old.unlink()
            with contextlib.suppress(FileNotFoundError):
                digest_file(old).unlink()


# -- Konsol (Sistem → Yedek)
def backups(env):
    """Newest first, with the digest yedek() wrote beside each one ("" when it is missing)."""
    folder = Path(env["YEDEK_DIR"])
    items = []
    for path in reversed(found(folder)) if folder.is_dir() else ():
        try:
            digest = digest_file(path).read_text(encoding="utf-8").split()[0]
        except (OSError, IndexError):
            digest = ""
        st = path.stat()
        items.append({"ad": path.name, "boyut": st.st_size, "tarih": int(st.st_mtime),
                      "sha256": digest if len(digest) == 64 else ""})
    return items


def job_view(env, running):
    """The last Konsol backup's progress; one left "calisiyor" by a unit that is gone reads as failed."""
    try:
        job = json.loads((Path(env["YEDEK_DIR"]) / JOB_FILE).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    if not isinstance(job, dict) or job.get("durum") not in ("calisiyor", "tamam", "hata"):
        return None
    view = {"durum": job["durum"], "adim": str(job.get("adim", "")), "mesaj": str(job.get("mesaj", "")),
            "baslangic": int(job.get("baslangic") or 0), "bitis": job.get("bitis") if isinstance(job.get("bitis"), int) else None,
            "dosya": str(job.get("dosya", ""))}
    if view["durum"] == "calisiyor" and not running:
        view.update(durum="hata", mesaj="Yedek yarıda kaldı; yeniden alın.", bitis=view["bitis"] or view["baslangic"])
    return view


def read_passphrase(path):
    """Konsol's passphrase file: read once and removed before anything else happens."""
    try:
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
    except OSError as err:
        raise YedekError("Parola dosyası okunamadı (%s)." % err.__class__.__name__) from None
    try:
        os.unlink(path)
        st = os.fstat(fd)
        require(st.st_uid == os.geteuid() and not st.st_mode & 0o077, "Parola dosyası root'a özel değil.")
        with os.fdopen(fd, "rb") as fh:
            fd = None
            return fh.read(MAX_PASSPHRASE * 4 + 1).decode("utf-8")
    finally:
        if fd is not None:
            os.close(fd)


def al(env, passphrase_file):
    """Konsol's backup: yedek() with its progress in YEDEK_DIR/.durum.json. Returns the exit status."""
    folder = Path(env["YEDEK_DIR"])
    job = {"durum": "calisiyor", "adim": "Başlıyor", "mesaj": "", "baslangic": int(time.time()), "bitis": None, "dosya": ""}

    def save(**change):
        job.update(change)
        write_private(folder / JOB_FILE, json.dumps(job, ensure_ascii=False))

    try:
        passphrase = read_passphrase(passphrase_file)
        folder.mkdir(mode=0o700, parents=True, exist_ok=True)
        save()
        path, size, digest = yedek(env, passphrase, lambda text: save(adim=text))
    except YedekError as err:
        message = str(err)
    except (OSError, KeyError, ValueError, master_settings.SettingsError) as err:
        message = "Yedek alınamadı (%s)." % err.__class__.__name__
    else:
        save(durum="tamam", adim="", mesaj="%s yazıldı" % path.name, bitis=int(time.time()), dosya=path.name)
        print("yedek: %s %d %s" % (path.name, size, digest), flush=True)
        return 0
    with contextlib.suppress(OSError):
        folder.mkdir(mode=0o700, parents=True, exist_ok=True)
        save(durum="hata", mesaj=message, bitis=int(time.time()))
    print("HATA: " + message, file=sys.stderr, flush=True)
    return 1


# -- restore
def read_archive(path, passphrase, into):
    """Decrypts and unpacks into a private folder; returns the manifest."""
    with gpg_home() as genv, passphrase_pipe(passphrase) as pfd, open(path, "rb") as source:
        gpg = subprocess.Popen(gpg_argv("coz", pfd), stdin=source, stdout=subprocess.PIPE, env=genv,
                               pass_fds=(pfd,), stderr=subprocess.PIPE)
        zst = subprocess.Popen(["zstd", "-q", "-d", "-c"], stdin=gpg.stdout, stdout=subprocess.PIPE,
                               stderr=subprocess.DEVNULL)
        gpg.stdout.close()
        problem = None
        try:
            with tarfile.open(fileobj=zst.stdout, mode="r|") as tar:
                tar.extractall(into, filter="data")
        except (tarfile.TarError, OSError, EOFError) as err:
            problem = err
        finally:
            zst.stdout.close()
            zrc = zst.wait()
            gpg.stderr.read()
            gpg.stderr.close()
            grc = gpg.wait()
        require(grc == 0, "Yedek açılamadı: parola yanlış ya da dosya bozuk.")
        require(zrc == 0 and problem is None, "Yedeğin içi okunamadı; dosya eksik ya da bozuk.")
    try:
        return json.loads((Path(into) / "manifest.json").read_text(encoding="utf-8"))
    except (OSError, ValueError) as err:
        raise YedekError("Yedekte manifest.json yok ya da okunamıyor.") from err


def tag_version(channel):
    tag = channel.rsplit(":", 1)[-1]
    return tuple(int(x) for x in tag.split(".") if x.isdigit())


def build_number(version):
    """2026.12.13-v2-292 -> 292 (the build servers compare); unreadable -> -1."""
    tail = version.rsplit("-", 1)[-1]
    return int(tail) if tail.isdigit() else -1


def check_manifest(env, info):
    require(info.get("bicim") == FORMAT, "Bu yedeğin biçimi (%s) bu sürümle açılmaz." % info.get("bicim"))
    require(str(info.get("obhut", {}).get("nesil")) == env.get("OBHUT_NESIL"),
            "Yedek Obhut'un %s. neslinden; bu sunucu %s. nesil." % (info.get("obhut", {}).get("nesil"), env.get("OBHUT_NESIL")))
    require(info.get("alan_adi") == env.get("LOCAL_DOMAIN"),
            "Yedeğin yerel alan adı '%s', bu sunucununki '%s'. Sunucuyu '%s' ile kurun."
            % (info.get("alan_adi"), env.get("LOCAL_DOMAIN"), info.get("alan_adi")))
    require(build_number(info.get("obhut", {}).get("yapi", "")) <= build_number(env.get("V2_VERSION", "")),
            "Yedek daha yeni bir Obhut yapısından (%s); önce bu sunucuyu güncelleyin." % info.get("obhut", {}).get("yapi"))
    backup, here = info.get("git", {}).get("kanal", ""), master_git.channel(env)
    require(tag_version(backup) <= tag_version(here),
            "Yedekteki Gitea (%s) bu kurulumdakinden (%s) yeni; önce Obhut'u güncelleyin." % (backup, here))


def require_clean(env):
    """A restore never overwrites a server in use: no repository, agent or WireGuard network yet."""
    require(not master_git.repositories(env), "Bu sunucuda Git depoları var; geri yükleme yalnız temiz kurulumda yapılır.")
    require(hub_counts(tunnel_dir(env) / "state.json")["ajanlar"] == 0,
            "Tünel merkezinde kayıtlı ajanlar var; geri yükleme yalnız temiz kurulumda yapılır.")
    nets = Path(env["WG_NETWORKS_FILE"])
    require(not nets.exists() or not nets.read_text(encoding="utf-8").strip(),
            "Bu sunucuda WireGuard ağları var; geri yükleme yalnız temiz kurulumda yapılır.")
    require(share_count(env) == 0, "Bu sunucuda klasör paylaşımları var; geri yükleme yalnız temiz kurulumda yapılır.")


def replace_tree(src, dst):
    """dst's contents become src's (dst itself, its owner and mode stay)."""
    dst.mkdir(parents=True, exist_ok=True)
    for child in list(dst.iterdir()):
        if child.is_dir() and not child.is_symlink():
            shutil.rmtree(child)
        else:
            child.unlink()
    if src.exists():
        for child in src.iterdir():
            shutil.move(str(child), str(dst / child.name))


def chown_tree(root, uid, gid):
    os.chown(root, uid, gid, follow_symlinks=False)
    for base, dirs, files in os.walk(root):
        for name in dirs + files:
            os.chown(os.path.join(base, name), uid, gid, follow_symlinks=False)


def lock_down(root):
    for base, dirs, files in os.walk(root):
        os.chmod(base, 0o700)
        for name in files:
            os.chmod(os.path.join(base, name), 0o600)


def share_folder(root, path, owner):
    """The shared folder at path under root, made (empty, the downloads account's) where it is missing; its
    identity. No step follows a link."""
    fd = master_shares.open_dir(root, [])
    try:
        for name in path:
            try:
                nxt = os.open(name, master_shares.DIR_FLAGS, dir_fd=fd)
            except FileNotFoundError:
                os.mkdir(name, 0o775, dir_fd=fd)
                os.chown(name, *owner, dir_fd=fd, follow_symlinks=False)
                nxt = os.open(name, master_shares.DIR_FLAGS, dir_fd=fd)
            os.close(fd)
            fd = nxt
        return master_shares.identity(fd)
    finally:
        os.close(fd)


def place(env, staged, info):
    """Puts the backup's files where this install keeps them; the services stay stopped. Everything that can
    fail without writing (the account, the hub's folder, the image) is settled before the first write."""
    uid, gid = master_git.account(env)
    hub = Path(os.path.realpath(tunnel_dir(env)))
    require(hub.is_dir(), "Tünel merkezinin klasörü yok (%s); kurulumu yeniden çalıştırın." % hub)
    pin = staged / "git" / "imaj"
    use_pin = pin.exists() and info["git"]["kanal"] == master_git.channel(env) and bool(info["git"].get("imaj"))
    if use_pin and run(["podman", "image", "exists", info["git"]["imaj"]], check=False)[0] != 0:
        run(["podman", "pull", "--quiet", info["git"]["imaj"]], timeout=master_indirme.PULL_SECONDS)
    shares = None
    if (staged / "paylasim" / "webdav.json").exists():
        try:
            shares = master_shares.load(str(staged / "paylasim" / "webdav.json"))
            for item in shares["items"]:
                master_shares.parts(item["path"])
        except (master_shares.ShareError, ValueError) as err:
            raise YedekError("Yedekteki paylaşım kaydı okunamadı: %s" % err) from err
        shares["root"] = env["SERVER_ROOT"]  # paths are relative to the root; this install's is the one that counts
    qpin = staged / "indirme" / "imaj"
    use_qpin = qpin.exists() and info.get("indirme", {}).get("kanal") == master_indirme.channel(env) and bool(info["indirme"].get("imaj"))
    if use_qpin and run(["podman", "image", "exists", info["indirme"]["imaj"]], check=False)[0] != 0:
        run(["podman", "pull", "--quiet", info["indirme"]["imaj"]], timeout=master_indirme.PULL_SECONDS)
    for unit in [master_git.service(env), env["TUNEL_UNIT"] + ".service", master_indirme.service(env), master_shares.UNIT]:
        run(["systemctl", "stop", unit], timeout=120, check=False)
    for name, target in (("config.env", env["CONFIG_FILE"]), ("ayarlar.json", env["SETTINGS_FILE"])):
        src = staged / "ayarlar" / name
        if src.exists():
            master_settings.atomic(target, src.read_bytes(), 0o600)
    wg = Path(env["WG_CONF_DIR"])
    replace_tree(staged / "wireguard", wg)
    os.chown(wg, 0, 0)
    lock_down(wg)
    # The hub's folder keeps its owner (the unit's dynamic user); what goes in gets the same owner, since systemd
    # changes nothing inside a folder whose own owner is already right.
    owner = hub.stat()
    for name in ("state.json", "tls"):
        src, dst = staged / "tunel" / name, hub / name
        if src.exists():
            if dst.is_dir():
                shutil.rmtree(dst)
            elif dst.exists():
                dst.unlink()
            shutil.move(str(src), str(dst))
            if dst.is_dir():
                lock_down(dst)
            else:
                os.chmod(dst, 0o600)
            chown_tree(dst, owner.st_uid, owner.st_gid)
    if use_pin:
        master_settings.atomic(master_git.pin_file(env), pin.read_bytes(), 0o600)
    data = Path(env["GIT_DATA_DIR"])
    replace_tree(staged / "git" / "veri", data)
    chown_tree(data, uid, gid)
    downloads = (int(env["DOWNLOADS_UID"]), int(env["DOWNLOADS_GID"]))
    if shares is not None:
        for item in shares["items"]:
            item["identity"] = share_folder(env["SERVER_ROOT"], master_shares.parts(item["path"]), downloads)
        master_shares.atomic(env["SHARE_STATE_FILE"], shares)
        os.chmod(env["SHARE_STATE_FILE"], 0o600)
    if use_qpin:
        master_settings.atomic(master_indirme.state_dir(env) / "imaj", qpin.read_bytes(), 0o600)
    qbit = Path(env["INDIRME_CONFIG_DIR"]) / "qBittorrent"
    for name in QBIT_FILES:
        src = staged / "indirme" / "qBittorrent" / name
        if src.is_file() and not src.is_symlink():
            for folder in [p for p in (qbit / name).parents if p == qbit or qbit in p.parents][::-1]:
                folder.mkdir(mode=0o750, parents=True, exist_ok=True)
                os.chown(folder, *downloads)
            master_settings.atomic(qbit / name, src.read_bytes(), 0o640, downloads)
    for iface in info["wireguard"].get("acik") or []:
        run(["systemctl", "enable", "--quiet", "wg-quick@%s.service" % iface], check=False)


def geri_yukle(env, path, passphrase, ask=None):
    """Checks the backup against this clean install and places it. ask(manifest) may refuse."""
    path = Path(path)
    require(path.is_file(), "Yedek dosyası bulunamadı: %s" % path)
    with install_lock(env):
        require_clean(env)
        work = Path(env["YEDEK_DIR"])
        work.mkdir(mode=0o700, parents=True, exist_ok=True)
        staged = Path(tempfile.mkdtemp(dir=work, prefix=".geri-yukle-"))
        try:
            info = read_archive(path, passphrase, staged)
            check_manifest(env, info)
            if ask is not None and not ask(info):
                return None
            place(env, staged, info)
        finally:
            shutil.rmtree(staged, ignore_errors=True)
    return info


# -- the check after a restore (and at any time)
def denetle(env, expected=None):
    """[(name, ok, text)]: every repository passes git fsck, every LFS object is on disk, the database is whole;
    after a restore (expected = the backup's manifest) the repository and agent counts match it."""
    rows = []
    data = Path(env["GIT_DATA_DIR"])
    repos = sorted(str(p.relative_to(data / "git" / "repositories")) for p in (data / "git" / "repositories").glob("*/*.git"))
    bad = []
    for repo in repos:
        rc = run(["podman", "exec", "-u", "git", master_git.name(env), "git", "-C", "/data/git/repositories/" + repo,
                  "fsck", "--no-progress", "--no-dangling"], timeout=900, check=False)[0]
        if rc != 0:
            bad.append(repo)
    want = (expected or {}).get("git", {}).get("depolar")
    ok = not bad and (want is None or want == len(repos))
    text = "bozuk: " + ", ".join(bad) if bad else "%d depo, git fsck temiz" % len(repos)
    if want is not None and want != len(repos):
        text += " (yedekte %d)" % want
    rows.append(("Git depoları", ok, text))
    db = data / "gitea" / "gitea.db"
    try:
        conn = sqlite3.connect("file:%s?mode=ro" % db, uri=True)
        whole = conn.execute("PRAGMA integrity_check").fetchone()[0] == "ok"
        oids = [r[0] for r in conn.execute("SELECT DISTINCT oid FROM lfs_meta_object")]
        conn.close()
    except sqlite3.Error as err:
        rows.append(("Gitea veritabanı", False, "okunamadı: %s" % err))
        return rows
    rows.append(("Gitea veritabanı", whole, "bütün" if whole else "integrity_check başarısız"))
    have, want = gitea_counts(db), {k: v for k, v in (expected or {}).get("git", {}).items() if k in ("kullanicilar", "tokenlar")}
    if have:
        rows.append(("Gitea hesapları", all(have[k] == v for k, v in want.items()),
                     "%d kullanıcı, %d token" % (have["kullanicilar"], have["tokenlar"])
                     + ("" if all(have[k] == v for k, v in want.items()) else
                        " (yedekte %d kullanıcı, %d token)" % (want.get("kullanicilar", 0), want.get("tokenlar", 0)))))
    lfs = data / "git" / "lfs"
    missing = [o for o in oids if not (lfs / o[0:2] / o[2:4] / o[4:]).is_file()]
    rows.append(("LFS dosyaları", not missing, "%d dosyanın hepsi yerinde" % len(oids) if not missing else "%d dosya eksik" % len(missing)))
    counts = hub_counts(tunnel_dir(env) / "state.json")
    want = (expected or {}).get("tunel")
    rows.append(("Tünel merkezi", want is None or want == counts,
                 "%d ajan, %d tünel kayıtlı" % (counts["ajanlar"], counts["kurallar"])
                 + ("" if want in (None, counts) else " (yedekte %d ajan, %d tünel)" % (want["ajanlar"], want["kurallar"]))))
    rows.append(share_row(env, (expected or {}).get("paylasim")))
    return rows


def share_row(env, want):
    """The shares and whether each still finds its folder."""
    try:
        data = master_shares.load(env["SHARE_STATE_FILE"])
    except FileNotFoundError:
        data = {"items": [], "root": env["SERVER_ROOT"]}
    except (master_shares.ShareError, OSError, ValueError) as err:
        return ("Paylaşımlar", False, "kayıt okunamadı: %s" % err)
    lost = []
    for item in data["items"]:
        try:
            fd = master_shares.open_dir(data["root"], master_shares.parts(item["path"]))
            try:
                ok = master_shares.identity(fd) == item["identity"]
            finally:
                os.close(fd)
        except (OSError, master_shares.ShareError):
            ok = False
        if not ok:
            lost.append(item["path"])
    count = len(data["items"])
    text = "%d paylaşım" % count + (", klasörü bulunamayan: " + ", ".join(lost) if lost else ", klasörlerin hepsi yerinde")
    if want is not None and want != count:
        text += " (yedekte %d)" % want
    return ("Paylaşımlar", not lost and want in (None, count), text)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--state", default=os.environ.get("STATE_FILE", "/etc/master-stack/state.env"))
    sub = parser.add_subparsers(dest="action", required=True)
    sub.add_parser("al").add_argument("parola_dosyasi")
    args = parser.parse_args()
    sys.exit(al(master_indirme.read_env(args.state), args.parola_dosyasi))


if __name__ == "__main__":
    main()
