"""DD-301: the Git server's fixed unit (master_git). The Quadlet files from state.env and the pin, the guard's
row, the locked configuration seeded only where none exists, and the repository count. No Podman, systemd or
root: the account is the test's own, commands are fakes, paths temporary."""
import os
from pathlib import Path
import pwd
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "panel"))
import master_git as git  # noqa: E402

DIGEST = "sha256:" + "a" * 64
REPO = "registry.example/code/gitea"
CHANNEL = REPO + ":1.0.0"


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = Path(self.tmp.name).resolve()
        self.env = {
            "GIT_UNIT": "master-git", "GIT_IMAGE": CHANNEL, "GIT_ACCOUNT": pwd.getpwuid(os.getuid()).pw_name,
            "GIT_STATE_DIR": str(root / "durum"), "GIT_DATA_DIR": str(root / "veri"), "GIT_BRIDGE": "ksl-git",
            "GIT_SUBNET": "10.90.1.0/24", "GIT_WEB_PORT": "62110", "KONTEYNER_BRIDGE_PREFIX": "ksl",
            "KONTEYNER_BIRIM_DIR": str(root / "birimler"), "DOWNLOADS_UID": "-5", "SBIN_DIR": "/usr/local/sbin",
            "STATE_FILE_PATH": "/etc/test/state.env", "LOCAL_DOMAIN": "ev.test",
        }
        (root / "durum").mkdir()
        (root / "birimler").mkdir()

    def pin(self, channel=CHANNEL):
        (Path(self.env["GIT_STATE_DIR"]) / "imaj").write_text("%s %s@%s\n" % (channel, REPO, DIGEST))


class Units(Base):
    def test_unit_is_pinned_published_on_loopback_and_guarded(self):
        self.pin()
        files = git.units(self.env)
        unit = files[self.env["KONTEYNER_BIRIM_DIR"] + "/master-git.container"]
        self.assertIn("Image=%s@%s\n" % (REPO, DIGEST), unit)
        self.assertIn("Pull=never\n", unit)
        self.assertIn("PublishPort=127.0.0.1:62110:3000/tcp\n", unit)
        self.assertIn("Volume=%s:/data:rw\n" % self.env["GIT_DATA_DIR"], unit)
        self.assertIn("USER_UID=%d USER_GID=%d" % (os.getuid(), os.getgid()), unit)
        self.assertIn("master_container_network.py --state /etc/test/state.env --check", unit)
        network = files[self.env["KONTEYNER_BIRIM_DIR"] + "/master-git.network"]
        self.assertIn("Subnet=10.90.1.0/24\n", network)
        self.assertIn("--interface-name=ksl-git\n", network)
        self.assertEqual(git.guard_row(self.env)["publications"],
                         [{"protocol": "tcp", "scope": "local", "host_ip": "127.0.0.1", "host_port": 62110, "port": 3000}])

    def test_no_unit_without_a_pin_for_the_current_channel(self):
        with self.assertRaises(git.GitError):
            git.units(self.env)
        self.pin(REPO + ":0.9.0")
        self.assertEqual(git.pinned(self.env), "")
        with self.assertRaises(git.GitError):
            git.units(self.env)

    def test_the_downloads_account_is_refused(self):
        self.env["DOWNLOADS_UID"] = str(os.getuid())
        with self.assertRaises(git.GitError):
            git.account(self.env)


class Seed(Base):
    def test_a_new_server_gets_a_locked_configuration_and_an_existing_one_is_kept(self):
        uid, gid = os.getuid(), os.getgid()
        self.assertTrue(git.seed_config(self.env, uid, gid))
        path = Path(self.env["GIT_DATA_DIR"]) / "gitea" / "conf" / "app.ini"
        text = path.read_text()
        for line in ("INSTALL_LOCK = true", "DISABLE_REGISTRATION = true", "REQUIRE_SIGNIN_VIEW = true", "DB_TYPE = sqlite3",
                     "ROOT_URL = http://git.ev.test/", "DISABLE_SSH = true"):
            self.assertIn(line + "\n", text)
        self.assertEqual(path.stat().st_mode & 0o777, 0o640)
        path.write_text("[server]\nROOT_URL = http://localhost:3000/\n")
        self.assertFalse(git.seed_config(self.env, uid, gid))
        self.assertEqual(path.read_text(), "[server]\nROOT_URL = http://localhost:3000/\n")


class View(Base):
    def test_repositories_are_counted_by_owner_and_name(self):
        root = Path(self.env["GIT_DATA_DIR"]) / "git" / "repositories"
        for repo in ("a/bir.git", "a/iki.git", "a/iki.wiki.git", "b/uc.git", "b/not-a-repo"):
            (root / repo).mkdir(parents=True)
        self.assertEqual(git.repositories(self.env), 3)
        self.pin()
        with mock.patch.object(git, "run", return_value=(0, "active\n", "")):
            view = git.view(self.env)
        self.assertEqual(view, {"adres": "http://git.ev.test", "durum": "active", "imaj": "%s@%s" % (REPO, DIGEST),
                                "surum": "1.0.0", "depolar": 3})

    def test_unreadable_repositories_are_unknown(self):
        self.assertIsNone(git.repositories(self.env))


if __name__ == "__main__":
    unittest.main()
