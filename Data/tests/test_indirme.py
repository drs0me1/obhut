"""DD-295: the download service's fixed unit (master_indirme). The Quadlet files from state.env and the two
state files, the pinned image, the torrent marker, the seeded configuration, the update check with a fake
registry answer and the log filter. No Podman, systemd or root: commands are fakes, paths temporary."""
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "panel"))
import master_indirme as indirme  # noqa: E402

DIGEST = "sha256:" + "a" * 64
OTHER = "sha256:" + "b" * 64
THIRD = "sha256:" + "c" * 64
REPO = "registry.example/media/qbittorrent"


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = Path(self.tmp.name).resolve()
        self.env = {
            "INDIRME_UNIT": "master-indirme", "INDIRME_IMAGE": REPO + ":latest", "INDIRME_STATE_DIR": str(root / "durum"),
            "INDIRME_CONFIG_DIR": str(root / "ayar"), "INDIRME_BRIDGE": "ksl-indirme", "INDIRME_SUBNET": "10.90.0.0/24",
            "INDIRME_WEB_PORT": "62100", "INDIRME_TORRENT_PORT": "6881", "KONTEYNER_BRIDGE_PREFIX": "ksl",
            "KONTEYNER_BIRIM_DIR": str(root / "birimler"), "KONTEYNER_BAGLAMA_DIR": "/run/test/baglama",
            "SERVER_ROOT": "/srv", "DOWNLOADS_PATH": "/srv/downloads", "DOWNLOADS_UID": str(os.getuid()),
            "DOWNLOADS_GID": str(os.getgid()), "SBIN_DIR": "/usr/local/sbin", "STATE_FILE_PATH": "/etc/test/state.env",
            "WAN_IPV4": "203.0.113.7",
        }
        (root / "durum").mkdir()
        (root / "birimler").mkdir()

    def pin(self, digest=DIGEST):
        (Path(self.env["INDIRME_STATE_DIR"]) / "imaj").write_text("%s@%s\n" % (REPO, digest))


class Units(Base):
    def test_unit_is_pinned_published_on_loopback_and_guarded(self):
        self.pin()
        files = indirme.units(self.env)
        unit = files[self.env["KONTEYNER_BIRIM_DIR"] + "/master-indirme.container"]
        self.assertIn("Image=%s@%s\n" % (REPO, DIGEST), unit)
        self.assertIn("Pull=never\n", unit)
        self.assertIn("PublishPort=127.0.0.1:62100:8080/tcp\n", unit)
        self.assertNotIn("6881:6881", unit)
        self.assertIn("master_container_network.py --state /etc/test/state.env --check", unit)
        self.assertIn('master_container_binds.py --state /etc/test/state.env bagla master-indirme "/srv/downloads"', unit)
        # The bind source is the anchor, never the path itself (DD-226).
        self.assertRegex(unit, r"Volume=/run/test/baglama/master-indirme/[0-9a-f]{16}:/downloads:rw\n")
        self.assertNotIn("Volume=/srv/downloads", unit)
        network = files[self.env["KONTEYNER_BIRIM_DIR"] + "/master-indirme.network"]
        self.assertIn("Subnet=10.90.0.0/24\n", network)
        self.assertIn("--interface-name=ksl-indirme\n", network)

    def test_torrent_port_is_published_only_with_the_marker(self):
        self.pin()
        self.assertEqual([p["scope"] for p in indirme.publications(self.env)], ["local"])
        indirme.torrent_marker(self.env).touch()
        unit = indirme.units(self.env)[self.env["KONTEYNER_BIRIM_DIR"] + "/master-indirme.container"]
        self.assertIn("PublishPort=203.0.113.7:6881:6881/tcp\n", unit)
        self.assertIn("PublishPort=203.0.113.7:6881:6881/udp\n", unit)
        row = indirme.guard_row(self.env)
        self.assertEqual((row["app"], row["interface"], len(row["publications"])), ("master-indirme", "ksl-indirme", 3))
        # Never on every address: without a WAN IPv4 address the port cannot open.
        for wan in ("", "0.0.0.0", "127.0.0.1", "2001:db8::1"):
            with self.subTest(wan=wan), self.assertRaises(indirme.IndirmeError):
                indirme.publications(dict(self.env, WAN_IPV4=wan))
        self.assertEqual([(p["protocol"], p["scope"]) for p in indirme.publications(self.env)],
                         [("tcp", "local"), ("tcp", "internet"), ("udp", "internet")])

    def test_no_unit_without_a_pinned_image_and_a_foreign_pin_is_refused(self):
        with self.assertRaises(indirme.IndirmeError):
            indirme.units(self.env)
        (Path(self.env["INDIRME_STATE_DIR"]) / "imaj").write_text("other.example/x@%s\n" % DIGEST)
        with self.assertRaises(indirme.IndirmeError):
            indirme.pinned(self.env)
        (Path(self.env["INDIRME_STATE_DIR"]) / "imaj").write_text(REPO + ":latest\n")
        with self.assertRaises(indirme.IndirmeError):
            indirme.pinned(self.env)

    def test_bad_values_stop_before_a_file_is_written(self):
        self.pin()
        for key, value in (("INDIRME_BRIDGE", "eth0"), ("INDIRME_SUBNET", "8.8.8.0/24"), ("INDIRME_TORRENT_PORT", "0"),
                           ("DOWNLOADS_PATH", "/etc"), ("INDIRME_UNIT", "a b")):
            with self.subTest(key=key), self.assertRaises((indirme.IndirmeError, indirme.master_container_binds.BindError)):
                indirme.units(dict(self.env, **{key: value}))

    def test_write_units_reloads_only_when_a_file_changed(self):
        self.pin()
        with mock.patch.object(indirme, "run") as run:
            self.assertTrue(indirme.write_units(self.env))
            self.assertFalse(indirme.write_units(self.env))
        self.assertEqual(run.call_count, 1)


class Torrent(Base):
    def switch(self, on, fail=None):
        calls = []
        def run(argv, **kw):
            calls.append(argv)
            if fail and argv[0].endswith(fail) and kw.get("check", True):
                raise indirme.IndirmeError("x")
            return 0, "", ""
        with mock.patch.object(indirme, "run", side_effect=run):
            indirme.torrent(self.env, on)
        return [Path(c[0]).name if c[0].startswith("/") else " ".join(c[:2]) for c in calls]

    def test_open_marks_then_applies_the_guard_then_restarts_and_close_reverses(self):
        self.pin()
        self.assertEqual(self.switch(True), ["master-firewall", "systemctl daemon-reload", "systemctl reset-failed", "systemctl restart"])
        self.assertTrue(indirme.torrent_open(self.env))
        self.assertEqual(self.switch(True), [])
        self.assertEqual(self.switch(False)[0], "master-firewall")
        self.assertFalse(indirme.torrent_open(self.env))

    def test_a_failed_guard_leaves_the_port_closed(self):
        self.pin()
        with self.assertRaises(indirme.IndirmeError):
            self.switch(True, fail="master-firewall")
        self.assertFalse(indirme.torrent_open(self.env))
        with self.assertRaises(indirme.IndirmeError):
            indirme.torrent(dict(self.env, WAN_IPV4=""), True)
        self.assertFalse(indirme.torrent_open(self.env))


class Config(Base):
    def test_seed_trusts_only_the_bridge_and_keeps_an_existing_file(self):
        indirme.seed_config(self.env)
        path = Path(self.env["INDIRME_CONFIG_DIR"]) / "qBittorrent" / "qBittorrent.conf"
        text = path.read_text()
        self.assertIn("WebUI\\AuthSubnetWhitelist=10.90.0.0/24\n", text)
        self.assertIn("Session\\DefaultSavePath=/downloads\n", text)
        self.assertIn("[LegalNotice]\nAccepted=true\n", text)
        self.assertIn("PortForwardingEnabled=false\n", text)
        path.write_text("mine\n")
        indirme.seed_config(self.env)
        self.assertEqual(path.read_text(), "mine\n")


class Update(Base):
    def answer(self, manifests, rc=0, local=(OTHER, DIGEST)):
        # The local image carries the index digest and its platform's (a multi-arch tag), in no fixed order.
        def run(argv, **kw):
            if argv[:3] == ["podman", "image", "inspect"]:
                return 0, json.dumps([{"RepoDigests": ["%s@%s" % (REPO, d) for d in local]}]), ""
            return rc, json.dumps({"manifests": manifests}), "bağlanamadı"
        return mock.patch.object(indirme, "run", side_effect=run)

    def manifest(self, digest, arch="amd64"):
        return {"digest": digest, "platform": {"architecture": arch, "os": "linux"}}

    def test_same_digest_is_current_and_another_is_new(self):
        self.pin()
        with self.answer([self.manifest(THIRD, "arm64"), self.manifest(DIGEST)]):
            self.assertEqual(indirme.update_status(self.env, "amd64")["durum"], "guncel")
        with self.answer([self.manifest(OTHER)]):
            self.assertEqual(indirme.update_status(self.env, "amd64")["durum"], "guncel")
        with self.answer([self.manifest(THIRD)]):
            self.assertEqual(indirme.update_status(self.env, "amd64")["durum"], "yeni")
        with self.answer([self.manifest(THIRD)], local=()):
            self.assertEqual(indirme.update_status(self.env, "amd64")["durum"], "denetlenemedi")

    def test_unreachable_registry_or_missing_platform_is_not_an_update(self):
        self.pin()
        with self.answer([], rc=1):
            self.assertEqual(indirme.update_status(self.env, "amd64")["durum"], "denetlenemedi")
        with self.answer([self.manifest(OTHER, "arm64")]):
            self.assertEqual(indirme.update_status(self.env, "amd64")["durum"], "denetlenemedi")

    def test_update_job_pins_restarts_and_reports(self):
        self.pin()
        with mock.patch.object(indirme, "pull", return_value="%s@%s" % (REPO, OTHER)), \
                mock.patch.object(indirme, "run") as run:
            indirme.guncelle(self.env)
        self.assertEqual(indirme.pinned(self.env), "%s@%s" % (REPO, OTHER))
        self.assertIn(["systemctl", "restart", "master-indirme.service"], [c.args[0] for c in run.call_args_list])
        report = json.loads((Path(self.env["INDIRME_STATE_DIR"]) / "guncelleme.json").read_text())
        self.assertEqual(report["durum"], "tamam")

    def test_failed_pull_keeps_the_pin_and_reports_the_failure(self):
        self.pin()
        with mock.patch.object(indirme, "pull", side_effect=indirme.IndirmeError("İmaj indirilemedi.")), \
                self.assertRaises(indirme.IndirmeError):
            indirme.guncelle(self.env)
        self.assertEqual(indirme.pinned(self.env), "%s@%s" % (REPO, DIGEST))
        report = json.loads((Path(self.env["INDIRME_STATE_DIR"]) / "guncelleme.json").read_text())
        self.assertEqual((report["durum"], report["mesaj"]), ("hata", "İmaj indirilemedi."))


class Log(unittest.TestCase):
    def test_lines_that_may_carry_a_password_are_dropped(self):
        view = indirme.log_lines("a\nA temporary password is provided for this session: X\nb\nc\n", 2)
        self.assertEqual(view, {"satirlar": ["b", "c"], "kesik": True})


class Usage(Base):
    def setUp(self):
        super().setUp()
        root = Path(self.tmp.name)
        self.cg = root / "cgroup" / "system.slice" / "master-indirme.service"
        self.cg.mkdir(parents=True)
        patcher = mock.patch.object(indirme, "CGROUP_ROOT", root / "cgroup")
        patcher.start()
        self.addCleanup(patcher.stop)
        self.write(2_000_000, 18_341_888)

    def write(self, cpu_usec, anon):
        (self.cg / "cpu.stat").write_text("usage_usec %d\nuser_usec 1\nsystem_usec 1\n" % cpu_usec)
        (self.cg / "memory.stat").write_text("anon %d\nfile 53747712\ninactive_file 12763136\n" % anon)

    def sample(self, group="/system.slice/master-indirme.service", rc=0):
        with mock.patch.object(indirme.subprocess, "run") as run, mock.patch.object(indirme.time, "monotonic_ns", return_value=10**10):
            run.return_value = mock.Mock(returncode=rc, stdout=group + "\n", stderr="")
            value = indirme.usage_sample(self.env)
        self.assertEqual(run.call_args.args[0][-1], "master-indirme.service")
        return value

    def test_two_reads_give_the_cpu_share_and_qbittorrent_gives_the_speeds(self):
        first = self.sample()
        self.assertEqual(first, {"cpu": 2_000_000_000, "at": 10**10, "mem": 18_341_888})
        moved = {"dl_info_speed": 5_000_000, "up_info_speed": 500_000, "dl_info_data": 3_000_000, "up_info_data": 400_000}
        view = indirme.usage(None, first, 4, moved)
        self.assertEqual(view, {"islemci": None, "bellek": 18_341_888, "alinan": 3_000_000, "gonderilen": 400_000,
                                "indirme_hizi": 5_000_000, "yukleme_hizi": 500_000})
        # 10 s later: one core busy for 2 s of 4 cores (5%); qBittorrent unread leaves its figures empty.
        second = dict(first, cpu=4_000_000_000, at=2 * 10**10)
        view = indirme.usage(first, second, 4, None)
        self.assertEqual((view["islemci"], view["indirme_hizi"], view["alinan"]), (5.0, None, None))

    def test_a_restart_or_unreadable_counters_give_no_share(self):
        first = self.sample()
        self.assertIsNone(indirme.usage(first, dict(first, cpu=1, at=first["at"] + 10**10), 2)["islemci"])
        for group in ("", "relative/path", "/system.slice/../x"):
            self.assertIsNone(self.sample(group), group)
        (self.cg / "memory.stat").write_text("file 1\n")
        self.assertIsNone(self.sample())

    def test_transfer_asks_qbittorrent_on_loopback_and_fails_soft(self):
        body = json.dumps({"dl_info_speed": 7, "up_info_speed": 3, "dl_info_data": 70, "up_info_data": 30, "x": 1}).encode()
        opener = mock.Mock()
        opener.open.return_value.__enter__ = lambda s: mock.Mock(read=lambda n: body)
        opener.open.return_value.__exit__ = lambda s, *a: False
        with mock.patch.object(indirme.urllib.request, "build_opener", return_value=opener):
            self.assertEqual(indirme.transfer(self.env),
                             {"dl_info_speed": 7, "up_info_speed": 3, "dl_info_data": 70, "up_info_data": 30})
            request = opener.open.call_args.args[0]
            self.assertEqual(request.full_url, "http://127.0.0.1:%s/api/v2/transfer/info" % self.env["INDIRME_WEB_PORT"])
            self.assertEqual(request.get_header("Host"), "127.0.0.1")
            opener.open.side_effect = OSError("refused")
            self.assertIsNone(indirme.transfer(self.env))


if __name__ == "__main__":
    unittest.main()
