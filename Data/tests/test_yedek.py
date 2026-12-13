"""DD-306: the backup and its restore. A whole round trip runs through the real tar and zstd pipe between two
temporary installs with real gpg where it is installed (else `cat`, the passphrase still on its own pipe);
systemctl and podman are replaced by a recorder, the account and hub folder by the test's own."""
import contextlib
import io
import json
import os
from pathlib import Path
import shutil
import sqlite3
import sys
import tempfile
import unittest
from unittest.mock import patch

DATA = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(DATA / "panel"))
import master_yedek as yedek  # noqa: E402

PASS = "dogru-at-pil-zimba"


def make_install(root, domain="ev"):
    root.mkdir(parents=True)
    env = {
        "OBHUT_NESIL": "3", "OBHUT_SURUM": "3.8.0", "V2_VERSION": "2026.12.13-v2-test", "LOCAL_DOMAIN": domain,
        "CONFIG_FILE": str(root / "config.env"), "SETTINGS_FILE": str(root / "ayarlar.json"),
        "SETTINGS_PENDING_FILE": str(root / "ayarlar-bekleyen.json"), "RUNTIME_DIR": str(root / "run"),
        "WG_CONF_DIR": str(root / "wireguard"), "WG_NETWORKS_FILE": str(root / "wireguard" / "networks"),
        "WG_STOPPED_FILE": str(root / "wireguard" / ".durduruldu"), "TUNEL_UNIT": "master-tunel",
        "GIT_UNIT": "master-git", "GIT_IMAGE": "docker.io/gitea/gitea:28.2.0", "GIT_ACCOUNT": "master-git",
        "GIT_STATE_DIR": str(root / "git-state"), "GIT_DATA_DIR": str(root / "git-data"),
        "YEDEK_DIR": str(root / "yedek"), "YEDEK_TUT": "2", "DOWNLOADS_UID": "-1", "DOWNLOADS_GID": "-1",
        "SERVER_ROOT": str(root / "srv"), "SHARE_STATE_FILE": str(root / "webdav.json"),
        "INDIRME_UNIT": "master-indirme", "INDIRME_IMAGE": "ghcr.io/linuxserver/qbittorrent:latest",
        "INDIRME_STATE_DIR": str(root / "indirme-state"), "INDIRME_CONFIG_DIR": str(root / "indirme"),
    }
    (root / "srv").mkdir()
    (root / "run").mkdir()
    (root / "hub").mkdir()
    (root / "git-data").mkdir()
    (root / "wireguard").mkdir()
    Path(env["CONFIG_FILE"]).write_text("LOCAL_DOMAIN=%s\nTIMEZONE=Europe/Berlin\n" % domain)
    return env


def fill_source(root, env):
    Path(env["CONFIG_FILE"]).write_text("LOCAL_DOMAIN=ev\nTIMEZONE=Europe/Berlin\nGENEL_AD=tunnel.example.com\n")
    Path(env["SETTINGS_FILE"]).write_text('{"dns": {"servers": ["9.9.9.9"]}}\n')
    wg = root / "wireguard"
    (wg / "networks").write_text("wg0\t61001\tEv\n")
    (wg / "wg0.conf").write_text("[Interface]\nPrivateKey = SRV\n")
    (wg / "clients-wg0").mkdir()
    (wg / "clients-wg0" / "tel.conf").write_text("[Interface]\nPrivateKey = TEL\nEndpoint = tunnel.example.com:61001\n")
    (root / "hub" / "state.json").write_text(json.dumps({"agents": [{"name": "ajan1"}, {"name": "ajan2"}], "rules": [{"id": "r1"}]}))
    (root / "hub" / "tls").mkdir()
    (root / "hub" / "tls" / "key.pem").write_text("KEY")
    (root / "hub" / "tls" / "cert.pem").write_text("CERT")
    Path(env["GIT_STATE_DIR"]).mkdir()
    (Path(env["GIT_STATE_DIR"]) / "imaj").write_text("docker.io/gitea/gitea:28.2.0 docker.io/gitea/gitea@sha256:" + "a" * 64 + "\n")
    data = root / "git-data"
    repo = data / "git" / "repositories" / "murat" / "obhut.git"
    repo.mkdir(parents=True)
    (repo / "HEAD").write_text("ref: refs/heads/main\n")
    oid = "ab" + "cd" + "e" * 60
    lfs = data / "git" / "lfs" / "ab" / "cd"
    lfs.mkdir(parents=True)
    (lfs / ("e" * 60)).write_bytes(b"big file")
    (data / "gitea" / "conf").mkdir(parents=True)
    (data / "gitea" / "conf" / "app.ini").write_text("[security]\nSECRET_KEY = s\n")
    for skip in ("tmp", "log", "sessions"):
        (data / "gitea" / skip).mkdir()
        (data / "gitea" / skip / "junk").write_text("x")
    media = root / "srv" / "media"
    media.mkdir()
    fd = os.open(media, os.O_RDONLY)
    ident = yedek.master_shares.identity(fd)
    os.close(fd)
    Path(env["SHARE_STATE_FILE"]).write_text(json.dumps({
        "schema": 5, "limits": {}, "root": env["SERVER_ROOT"], "blocked": [".cop"], "items": [{
            "id": "a" * 24, "created": 1, "changed": 1, "path": "media", "identity": ident, "name": "media",
            "username": "tv", "enabled": True, "permission": "ro", "expires": None, "salt": "00", "hash": "11"}]}))
    Path(env["INDIRME_STATE_DIR"]).mkdir()
    (Path(env["INDIRME_STATE_DIR"]) / "imaj").write_text("ghcr.io/linuxserver/qbittorrent@sha256:" + "b" * 64 + "\n")
    qbit = Path(env["INDIRME_CONFIG_DIR"]) / "qBittorrent"
    (qbit / "rss").mkdir(parents=True)
    (qbit / "BT_backup").mkdir()
    (qbit / "logs").mkdir()
    (qbit / "qBittorrent.conf").write_text("[Preferences]\nWebUI\\Password_PBKDF2=x\n")
    (qbit / "categories.json").write_text('{"film": {}}')
    (qbit / "rss" / "feeds.json").write_text("{}")
    (qbit / "BT_backup" / "t.torrent").write_text("torrent")
    (qbit / "logs" / "qbittorrent.log").write_text("log")
    db = sqlite3.connect(data / "gitea" / "gitea.db")
    db.execute("CREATE TABLE user (id INTEGER)")
    db.execute("CREATE TABLE access_token (id INTEGER)")
    db.executemany("INSERT INTO user VALUES (?)", [(1,), (2,)])
    db.execute("INSERT INTO access_token VALUES (1)")
    db.execute("CREATE TABLE lfs_meta_object (oid TEXT)")
    db.execute("INSERT INTO lfs_meta_object VALUES (?)", (oid,))
    db.commit()
    db.close()


class Recorder:
    """systemctl and podman: what was asked, and 0 for the units that are active or enabled."""

    def __init__(self, ok=()):
        self.calls, self.ok = [], set(ok)

    def __call__(self, argv, timeout=60, check=True, env=None):
        self.calls.append(argv)
        if argv[:2] in (["systemctl", "is-active"], ["systemctl", "is-enabled"]):
            return (0 if argv[-1] in self.ok else 3), "", ""
        return 0, "", ""


@unittest.skipUnless(shutil.which("zstd"), "zstd yok")
class RoundTrip(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp()).resolve()  # macOS: /var is a link
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.src_root, self.dst_root = self.tmp / "src", self.tmp / "dst"
        self.src, self.dst = make_install(self.src_root), make_install(self.dst_root)
        fill_source(self.src_root, self.src)
        self.patches = [] if shutil.which("gpg") else [patch.object(yedek, "gpg_argv", lambda mode, fd: ["cat"])]
        self.patches += [patch.object(yedek.master_git, "account", lambda env: (os.getuid(), os.getgid())),
                        patch.object(yedek.os, "chown")]
        for p in self.patches:
            p.start()
            self.addCleanup(p.stop)

    def on(self, root, recorder):
        return [patch.object(yedek, "run", recorder), patch.object(yedek, "tunnel_dir", lambda env: root / "hub")]

    def backup(self, recorder=None):
        recorder = recorder or Recorder(ok=("master-git.service", "wg-quick@wg0.service"))
        ps = self.on(self.src_root, recorder)
        for p in ps:
            p.start()
        try:
            return yedek.yedek(self.src, PASS), recorder
        finally:
            for p in ps:
                p.stop()

    def restore(self, path, ask=None):
        recorder = Recorder()
        ps = self.on(self.dst_root, recorder)
        for p in ps:
            p.start()
        try:
            return yedek.geri_yukle(self.dst, path, PASS, ask), recorder
        finally:
            for p in ps:
                p.stop()

    def test_a_backup_restores_onto_a_clean_install(self):
        (path, size, digest), rec = self.backup()
        self.assertEqual(path.stat().st_mode & 0o777, 0o600)
        self.assertEqual(oct(path.parent.stat().st_mode & 0o777), oct(0o700))
        self.assertEqual(len(digest), 64)
        self.assertGreater(size, 0)
        # Gitea is stopped while its data is read, and started again.
        self.assertIn(["systemctl", "stop", "master-git.service"], rec.calls)
        self.assertIn(["systemctl", "start", "master-git.service"], rec.calls)

        info, rec = self.restore(path)
        self.assertEqual(info["genel_ad"], "tunnel.example.com")
        self.assertEqual((info["git"]["depolar"], info["tunel"], info["wireguard"]["acik"]),
                         (1, {"ajanlar": 2, "kurallar": 1}, ["wg0"]))
        d = self.dst_root
        self.assertIn("GENEL_AD=tunnel.example.com", Path(self.dst["CONFIG_FILE"]).read_text())
        self.assertIn("9.9.9.9", Path(self.dst["SETTINGS_FILE"]).read_text())
        self.assertEqual((d / "wireguard" / "clients-wg0" / "tel.conf").stat().st_mode & 0o777, 0o600)
        self.assertIn("PrivateKey = SRV", (d / "wireguard" / "wg0.conf").read_text())
        self.assertEqual(json.loads((d / "hub" / "state.json").read_text())["agents"][1]["name"], "ajan2")
        self.assertEqual((d / "hub" / "tls" / "key.pem").read_text(), "KEY")
        self.assertTrue((d / "git-data" / "git" / "repositories" / "murat" / "obhut.git" / "HEAD").is_file())
        self.assertIn("SECRET_KEY", (d / "git-data" / "gitea" / "conf" / "app.ini").read_text())
        for skip in ("tmp", "log", "sessions"):
            self.assertFalse((d / "git-data" / "gitea" / skip).exists(), skip)
        self.assertTrue((Path(self.dst["GIT_STATE_DIR"]) / "imaj").read_text().startswith("docker.io/gitea/gitea:28.2.0 "))
        self.assertIn(["systemctl", "enable", "--quiet", "wg-quick@wg0.service"], rec.calls)
        # Shares come back bound to a new, empty folder; qBittorrent's settings and pin, not its torrents or log.
        self.assertEqual((info["paylasim"], info["git"]["kullanicilar"], info["git"]["tokenlar"]), (1, 2, 1))
        self.assertTrue((d / "srv" / "media").is_dir())
        reg = json.loads(Path(self.dst["SHARE_STATE_FILE"]).read_text())
        self.assertEqual((reg["items"][0]["id"], reg["items"][0]["hash"]), ("a" * 24, "11"))
        self.assertEqual(Path(self.dst["SHARE_STATE_FILE"]).stat().st_mode & 0o777, 0o600)
        qbit = d / "indirme" / "qBittorrent"
        self.assertIn("Password_PBKDF2", (qbit / "qBittorrent.conf").read_text())
        self.assertTrue((qbit / "rss" / "feeds.json").is_file())
        self.assertFalse((qbit / "BT_backup").exists() or (qbit / "logs").exists())
        self.assertIn("b" * 64, (d / "indirme-state" / "imaj").read_text())
        for unit in ("master-indirme.service", "master-paylasim.service"):
            self.assertIn(["systemctl", "stop", unit], rec.calls)
        self.assertEqual(list(Path(self.dst["YEDEK_DIR"]).glob(".geri-yukle-*")), [], "the staging folder is removed")
        if shutil.which("gpg"):
            with self.assertRaisesRegex(yedek.YedekError, "parola yanlış"):
                yedek.read_archive(path, "baska-bir-parola", tempfile.mkdtemp(dir=self.tmp))

        # The check finds every repository, the database and every LFS object; a missing object is named.
        with patch.object(yedek, "run", Recorder()), patch.object(yedek, "tunnel_dir", lambda env: d / "hub"):
            rows = yedek.denetle(self.dst, info)
            self.assertTrue(all(ok for _, ok, _ in rows), rows)
            self.assertIn(("Gitea hesapları", True, "2 kullanıcı, 1 token"), rows)
            self.assertIn(("Paylaşımlar", True, "1 paylaşım, klasörlerin hepsi yerinde"), rows)
            (d / "srv" / "media").rmdir()
            self.assertIn(("Paylaşımlar", False, "1 paylaşım, klasörü bulunamayan: media"), yedek.denetle(self.dst, info))
            info["git"]["depolar"] = 2
            self.assertIn(("Git depoları", False, "1 depo, git fsck temiz (yedekte 2)"), yedek.denetle(self.dst, info))
            shutil.rmtree(d / "git-data" / "git" / "lfs")
            self.assertIn(("LFS dosyaları", False, "1 dosya eksik"), yedek.denetle(self.dst))

    def test_a_restore_refuses_another_domain_a_used_server_and_a_bad_file(self):
        (path, _, _), _ = self.backup()
        Path(self.dst["CONFIG_FILE"]).write_text("LOCAL_DOMAIN=lab\n")
        self.dst["LOCAL_DOMAIN"] = "lab"
        with self.assertRaisesRegex(yedek.YedekError, "'ev' ile kurun"):
            self.restore(path)
        self.dst["LOCAL_DOMAIN"] = "ev"
        repo = self.dst_root / "git-data" / "git" / "repositories" / "u" / "r.git"
        repo.mkdir(parents=True)
        with self.assertRaisesRegex(yedek.YedekError, "Git depoları var"):
            self.restore(path)
        shutil.rmtree(self.dst_root / "git-data" / "git")
        shutil.copy(self.src["SHARE_STATE_FILE"], self.dst["SHARE_STATE_FILE"])
        with self.assertRaisesRegex(yedek.YedekError, "klasör paylaşımları var"):
            self.restore(path)
        os.unlink(self.dst["SHARE_STATE_FILE"])
        # The operator says no: nothing moves.
        self.assertIsNone(self.restore(path, ask=lambda info: False)[0])
        self.assertFalse((self.dst_root / "wireguard" / "wg0.conf").exists())
        with patch.object(yedek, "gpg_argv", lambda mode, fd: ["sh", "-c", "cat >/dev/null; exit 2"]):
            with self.assertRaisesRegex(yedek.YedekError, "parola yanlış ya da dosya bozuk"):
                self.restore(path)

    def test_a_missing_part_or_a_failed_restart_fails_the_backup(self):
        shutil.rmtree(self.src_root / "hub" / "tls")
        with self.assertRaisesRegex(yedek.YedekError, "tls yok"):
            self.backup()
        (self.src_root / "hub" / "tls").mkdir()

        class NoStart(Recorder):
            def __call__(self, argv, timeout=60, check=True, env=None):
                if argv[:2] == ["systemctl", "start"]:
                    self.calls.append(argv)
                    return 1, "", ""
                return super().__call__(argv, timeout, check, env)
        with self.assertRaisesRegex(yedek.YedekError, "yeniden başlatılamadı"):
            self.backup(NoStart(ok=("master-git.service",)))
        self.assertEqual(list(Path(self.src["YEDEK_DIR"]).iterdir()), [], "no file is left behind")

    def test_short_passphrases_pending_changes_and_old_backups(self):
        with self.assertRaisesRegex(yedek.YedekError, "en az 12"):
            yedek.yedek(self.src, "kisa")
        Path(self.src["SETTINGS_PENDING_FILE"]).write_text("{}")
        with self.assertRaisesRegex(yedek.YedekError, "onay bekleyen"):
            self.backup()
        os.unlink(self.src["SETTINGS_PENDING_FILE"])
        folder = Path(self.src["YEDEK_DIR"])
        folder.mkdir(mode=0o700)
        for n in range(3):
            old = folder / ("obhut-yedek-2026010%d-0000-3.7.0.tar.zst.gpg" % n)
            old.write_text("x")
            os.utime(old, (1000 + n, 1000 + n))
            yedek.digest_file(old).write_text("0" * 64 + "  " + old.name + "\n")
        stale = folder / ".yaziliyor-eski"
        stale.write_text("yarim")
        (path, _, digest), _ = self.backup()
        kept = sorted(p.name for p in folder.glob("obhut-yedek-*"))
        self.assertEqual(kept, sorted(["obhut-yedek-20260102-0000-3.7.0.tar.zst.gpg", path.name,
                                       "obhut-yedek-20260102-0000-3.7.0.tar.zst.gpg.sha256", path.name + ".sha256"]))
        self.assertEqual(yedek.digest_file(path).read_text(), "%s  %s\n" % (digest, path.name))
        self.assertFalse(stale.exists())  # a killed run's leftover goes at the next start

    def test_a_newer_gitea_in_the_backup_is_refused(self):
        info = {"bicim": 1, "obhut": {"nesil": "3", "yapi": "2026.12.20-v2-999"}, "alan_adi": "ev",
                "git": {"kanal": "docker.io/gitea/gitea:28.2.0"}}
        self.dst["V2_VERSION"] = "2026.12.13-v2-292"
        with self.assertRaisesRegex(yedek.YedekError, "daha yeni bir Obhut"):
            yedek.check_manifest(self.dst, info)
        info["obhut"]["yapi"] = "2026.12.13-v2-292"
        info["git"]["kanal"] = "docker.io/gitea/gitea:29.0.0"
        with self.assertRaisesRegex(yedek.YedekError, "Obhut'u güncelleyin"):
            yedek.check_manifest(self.dst, info)
        info["git"]["kanal"] = "docker.io/gitea/gitea:28.1.9"
        yedek.check_manifest(self.dst, info)

    def test_konsol_run_reads_and_removes_the_passphrase_and_reports(self):
        secret = self.tmp / "parola"
        secret.write_text(PASS)
        secret.chmod(0o600)
        ps = self.on(self.src_root, Recorder(ok=("master-git.service",)))
        for p in ps:
            p.start()
        try:
            with contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(yedek.al(self.src, str(secret)), 0)
        finally:
            for p in ps:
                p.stop()
        self.assertFalse(secret.exists())
        job = yedek.job_view(self.src, False)
        self.assertEqual((job["durum"], job["adim"]), ("tamam", ""))
        listed = yedek.backups(self.src)
        self.assertEqual([f["ad"] for f in listed], [job["dosya"]])
        self.assertEqual(listed[0]["sha256"], yedek.sha256(Path(self.src["YEDEK_DIR"]) / job["dosya"]))
        # A passphrase file anyone else could read is refused (and still removed); a missing one fails the run.
        secret.write_text(PASS)
        secret.chmod(0o644)
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(yedek.al(self.src, str(secret)), 1)
        self.assertFalse(secret.exists())
        self.assertIn("özel değil", yedek.job_view(self.src, False)["mesaj"])
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(yedek.al(self.src, str(secret)), 1)
        self.assertEqual(yedek.job_view(self.src, False)["durum"], "hata")

    def test_a_run_whose_unit_is_gone_reads_as_failed(self):
        folder = Path(self.src["YEDEK_DIR"])
        folder.mkdir(mode=0o700)
        (folder / yedek.JOB_FILE).write_text(json.dumps({"durum": "calisiyor", "adim": "Git verisi", "baslangic": 5, "bitis": None}))
        self.assertEqual(yedek.job_view(self.src, True)["durum"], "calisiyor")
        gone = yedek.job_view(self.src, False)
        self.assertEqual((gone["durum"], gone["bitis"]), ("hata", 5))
        (folder / yedek.JOB_FILE).write_text("{bozuk")
        self.assertIsNone(yedek.job_view(self.src, False))


class KonsolBackup(unittest.TestCase):
    """Sistem → Yedek in the root backend: the unit it starts, the private passphrase file, the listing and the
    download link, the only API read let through without X-Konsol (same origin only)."""

    def setUp(self):
        import test_resources
        import master_update
        self.panel, self.UpdateError, self.unix_get = test_resources.panel, master_update.UpdateError, test_resources.unix_get
        self.start_unix = test_resources.start_unix
        self.root = Path(tempfile.mkdtemp()).resolve()
        self.addCleanup(shutil.rmtree, self.root, True)
        self.bin = self.root / "sbin"
        self.bin.mkdir()
        (self.root / "run").mkdir()
        self.active = self.bin / "active"
        self.active.write_text("")
        for name, body in {
            "systemd-run": 'd="$(dirname "$0")"; [ -f "$d/fail" ] && { echo "Unit master-yedek.service was already loaded" >&2; exit 1; }\n'
                           'eval last=\\${$#}; cat "$last" > "$d/seen"; printf "%s\\n" "$*" >> "$d/calls"',
            "systemctl": 'for u in $(cat "$(dirname "$0")/active"); do case "$u" in $(eval echo \\${$#})) echo "$u loaded active running x";; esac; done'}.items():
            path = self.bin / name
            path.write_text("#!/bin/sh\n" + body + "\n")
            path.chmod(0o755)
        self.folder = self.root / "yedek"
        self.pending = self.root / "bekleyen.json"
        self.state = self.root / "state.env"
        self.state.write_text("LOCAL_DOMAIN=test\nYEDEK_DIR=%s\nYEDEK_TUT=2\nYEDEK_UNIT=master-yedek.service\nRUNTIME_DIR=%s\n"
                              "SBIN_DIR=%s\nGUNCELLEME_UNIT=master-guncelle.service\nONARIM_UNIT=master-onar.service\n"
                              "ONARIM_DURUM_FILE=%s\nSETTINGS_PENDING_FILE=%s\n"
                              % (self.folder, self.root / "run", self.bin, self.root / "onarim.json", self.pending))
        tools = patch.object(self.panel, "TOOL_PATH", "%s:%s" % (self.bin, self.panel.TOOL_PATH))
        tools.start()
        self.addCleanup(tools.stop)
        import types
        self.p = self.panel.Panel(types.SimpleNamespace(state=str(self.state)))

    def calls(self):
        path = self.bin / "calls"
        return path.read_text().splitlines() if path.exists() else []

    def test_start_hands_the_passphrase_over_in_a_private_file(self):
        self.p.backup_start(PASS)
        secret = self.root / "run" / "yedek-parola"
        [call] = self.calls()
        self.assertIn("--unit=master-yedek.service", call)
        self.assertTrue(call.endswith("master_yedek.py --state %s al %s" % (self.state, secret)))
        self.assertNotIn(PASS, call)
        self.assertEqual((self.bin / "seen").read_text(), PASS)
        self.assertEqual(secret.stat().st_mode & 0o777, 0o600)
        # A file a worker never read is replaced at the next start.
        self.p.backup_start(PASS + "x")
        self.assertEqual((self.bin / "seen").read_text(), PASS + "x")

    def test_refusals_and_a_failed_start(self):
        for bad in ("kisa", PASS + "\nikinci-satir", PASS + "\ud800"):
            with self.assertRaises(self.UpdateError) as err:
                self.p.backup_start(bad)
            self.assertEqual(err.exception.status, 400, repr(bad))
        for unit, word in (("master-yedek.service", "zaten"), ("master-guncelle.service", "Güncelleme"), ("master-onar.service", "Onarım")):
            self.active.write_text(unit)
            with self.assertRaises(self.UpdateError) as err:
                self.p.backup_start(PASS)
            self.assertEqual((err.exception.status, word in str(err.exception)), (409, True))
        self.active.write_text("")
        self.pending.write_text("{}")
        with self.assertRaises(self.UpdateError) as err:
            self.p.backup_start(PASS)
        self.assertEqual(err.exception.status, 409)
        self.pending.unlink()
        self.assertEqual(self.calls(), [])
        (self.bin / "fail").write_text("")
        with self.assertRaises(self.UpdateError) as err:
            self.p.backup_start(PASS)
        self.assertEqual(err.exception.status, 502)
        self.assertFalse((self.root / "run" / "yedek-parola").exists())

    def test_repair_and_reboot_wait_for_a_backup(self):
        self.active.write_text("master-yedek.service")
        for start in (lambda: self.p.repair_start("onar"), self.p.reboot_start):
            with self.assertRaises(self.UpdateError) as err:
                start()
            self.assertEqual(err.exception.status, 409)
            self.assertIn("Yedek", str(err.exception))

    def test_info_and_activity(self):
        self.assertEqual(self.p.backup_info(), {"kurulu": True, "calisiyor": False, "is": None, "dosyalar": [], "tut": 2})
        self.folder.mkdir()
        old, new = (self.folder / ("obhut-yedek-2026121%d-0300-3.8.0.tar.zst.gpg" % n) for n in (2, 3))
        for n, path in enumerate((old, new)):
            path.write_bytes(b"x" * (n + 1))
            os.utime(path, (1000 + n, 1000 + n))
        yedek.digest_file(new).write_text("f" * 64 + "  " + new.name + "\n")
        (self.folder / ".yaziliyor-abc").write_text("")
        (self.folder / yedek.JOB_FILE).write_text(json.dumps({"durum": "calisiyor", "adim": "Git verisi okunuyor", "baslangic": 9}))
        self.active.write_text("master-yedek.service")
        info = self.p.backup_info()
        self.assertEqual([(f["ad"], f["boyut"], f["sha256"]) for f in info["dosyalar"]], [(new.name, 2, "f" * 64), (old.name, 1, "")])
        self.assertTrue(info["calisiyor"])
        self.assertEqual(self.p.jobs()["items"], [{"tur": "yedek", "id": "yedek", "ad": "Yedek", "durum": "calisiyor",
                                                   "adim": "Git verisi okunuyor", "bitis": None}])

    def test_git_may_only_be_stopped_during_a_backup(self):
        self.active.write_text("master-yedek.service")
        ran = []
        self.p.git_worker = lambda action: (ran.append(action), (200, {"ok": True}))[1]

        class Handler(self.panel.Handler):
            def log_message(self, *_args):
                pass
        Handler.panel = self.p
        _server, sock = self.start_unix(self, Handler)
        post = lambda action: self.unix_get(sock, "/api/konsol/git/eylem", {"X-Konsol": "1", "Content-Type": "application/json"},
                                            "POST", json.dumps({"eylem": action}))[0]
        self.assertEqual([post("baslat"), post("yeniden-baslat"), post("durdur")], [409, 409, 200])
        self.assertEqual(ran, ["durdur"])
        # HEAD is no exception to X-Konsol.
        self.folder.mkdir()
        name = "obhut-yedek-20261213-0300-3.8.0.tar.zst.gpg"
        (self.folder / name).write_bytes(b"x")
        self.assertEqual(self.unix_get(sock, "/api/konsol/yedek/dosya/" + name, {"Sec-Fetch-Site": "same-origin"}, "HEAD")[0], 403)

    def test_download_link(self):
        self.folder.mkdir()
        name = "obhut-yedek-20261213-0300-3.8.0.tar.zst.gpg"
        (self.folder / name).write_bytes(b"\x8c" * 3000000)
        (self.folder / "obhut-yedek-20261213-0301-3.8.0.tar.zst.gpg").symlink_to(self.state)

        class Handler(self.panel.Handler):
            def log_message(self, *_args):
                pass
        Handler.panel = self.p
        _server, sock = self.start_unix(self, Handler)
        url = "/api/konsol/yedek/dosya/" + name
        status, headers, body = self.unix_get(sock, url, {"Sec-Fetch-Site": "same-origin"})
        self.assertEqual((status, len(body), headers["Content-Length"]), (200, 3000000, "3000000"))
        self.assertEqual(headers["Content-Disposition"], 'attachment; filename="%s"' % name)
        for refused in ({}, {"Sec-Fetch-Site": "none"}, {"Sec-Fetch-Site": "cross-site"}, {"X-Konsol": "1", "Sec-Fetch-Site": "same-site"}):
            self.assertEqual(self.unix_get(sock, url, refused)[0], 403, refused)
        # The exception is this read alone: the listing and the start still need X-Konsol.
        self.assertEqual(self.unix_get(sock, "/api/konsol/yedek", {"Sec-Fetch-Site": "same-origin"})[0], 403)
        self.assertEqual(self.unix_get(sock, "/api/konsol/yedek", {"X-Konsol": "1"})[0], 200)
        link = {"Sec-Fetch-Site": "same-origin"}
        for other in ("obhut-yedek-20261213-0301-3.8.0.tar.zst.gpg", "obhut-yedek-20261213-0302-3.8.0.tar.zst.gpg",
                      "state.env", "..%2Fstate.env"):
            self.assertIn(self.unix_get(sock, "/api/konsol/yedek/dosya/" + other, link)[0], (400, 404), other)


if __name__ == "__main__":
    unittest.main()
