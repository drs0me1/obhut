"""DD-268: obhut, the root CLI for the server's state and its recovery over SSH. Commands are checked
against a fake backend (the exact requests they send and what they print); the socket client is checked
against the real backend on a Unix socket, as root's own caller ("yerel")."""
import contextlib
import io
import json
from pathlib import Path
import sys
import tempfile
import types
import unittest
from unittest.mock import patch

import test_resources

DATA = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(DATA / "panel"))
import master_obhut as obhut  # noqa: E402
import master_tunel  # noqa: E402


class FakeKonsol:
    """Answers GETs from `reads` (a route → reply or an ObhutError) and records POSTs."""

    def __init__(self, reads, replies=None):
        self.reads, self.replies, self.posts = reads, replies or {}, []

    def get(self, route):
        value = self.reads[route]
        if isinstance(value, Exception):
            raise value
        return value

    def post(self, route, data):
        self.posts.append((route, data))
        return self.replies.get(route, {"ok": True})


def run(argv, konsol, root=True):
    out, err = io.StringIO(), io.StringIO()
    with patch.object(obhut, "Konsol", return_value=konsol), patch.object(obhut, "read_env", return_value={}), \
         patch.object(obhut.os, "geteuid", return_value=0 if root else 1000), \
         contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = obhut.main(argv)
    return code, out.getvalue(), err.getvalue()


class CommandTests(unittest.TestCase):
    def test_status_reads_the_backend_and_falls_back_to_systemd(self):
        konsol = FakeKonsol({
            "/api/konsol/kaynaklar": {"surum": "1.2.0", "version": "v2-252", "host": "sunucu", "domain": "ev",
                                      "net": {"tailscale": "100.64.0.2", "wan": "203.0.113.10"}},
            "/api/konsol/saglik": {"status": "warn", "checks": [{"name": "Disk", "status": "warn", "detail": "%91 dolu"},
                                                                 {"name": "Servisler", "status": "ok", "detail": ""}]},
            "/api/konsol/bekleyen": {"bekleyen": {"id": "abc"}},
            "/api/konsol/guncelleme": {"kurulu": "v2-252", "son": "v2-253", "son_surum": "1.3.0", "yeni": True}})
        code, out, _ = run(["durum"], konsol)
        self.assertEqual(code, 0)
        for text in ("Obhut 1.2.0 (yapı v2-252) · sunucu", "Konsol: http://panel.ev (Tailscale)",
                     "Adresler: Tailscale 100.64.0.2 · internet 203.0.113.10", "Yeni sürüm var: 1.3.0 (sudo obhut guncelle)",
                     "Sağlık: dikkat", "  ! Disk: %91 dolu", "sudo obhut geri-al"):
            self.assertIn(text, out)
        self.assertNotIn("Servisler:", out)
        self.assertNotIn("Uygulamalar", out)
        code, out, _ = run(["durum", "--json"], konsol)
        self.assertEqual(sorted(json.loads(out)), ["bekleyen", "guncelleme", "kaynaklar", "saglik"])
        # The backend does not answer: the units from systemd and the way to repair.
        down = FakeKonsol({"/api/konsol/kaynaklar": obhut.ObhutError("Konsol'un arka ucuna ulaşılamadı")})
        with patch.object(obhut, "unit_states", return_value={"caddy": "active", "master-panel": "failed"}):
            code, out, _ = run(["durum"], down)
        self.assertEqual(code, 1)
        self.assertIn("Konsol yanıt vermiyor", out)
        self.assertIn("master-panel", out)
        self.assertIn("sudo obhut onar", out)

    def test_checks_and_repairs_run_the_root_tool(self):
        with patch.object(obhut, "run_tool", return_value=0) as tool:
            self.assertEqual(run(["denetle"], FakeKonsol({}))[0], 0)
            self.assertEqual(run(["onar"], FakeKonsol({}))[0], 0)
        self.assertEqual([c.args for c in tool.call_args_list], [("master-onar", "--denetle"), ("master-onar",)])

    def test_the_account_application_and_access_commands_are_gone(self):
        # Generation 3: no Konsol account, no applications, no access rows.
        for argv in (["hesap", "durum"], ["uygulama", "liste"], ["erisim", "liste"], ["yayin", "liste"]):
            with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
                obhut.parser().parse_args(argv)

    def test_a_pending_change_is_rolled_back(self):
        konsol = FakeKonsol({"/api/konsol/bekleyen": {"bekleyen": {"id": "abc"}}})
        self.assertEqual(run(["geri-al"], konsol)[0], 0)
        self.assertEqual(konsol.posts, [("/api/konsol/ayarlar/geri-al", {"id": "abc"})])
        nothing = FakeKonsol({"/api/konsol/bekleyen": {"bekleyen": None}})
        code, out, _ = run(["geri-al"], nothing)
        self.assertEqual((code, nothing.posts), (0, []))
        self.assertIn("Onay bekleyen bir ayar değişikliği yok.", out)

    def test_an_update_starts_only_when_newer_and_confirmed(self):
        current = FakeKonsol({"/api/konsol/guncelleme?yenile=1": {"kurulu": "v2-253", "son": "v2-252", "commit": "a" * 40,
                                                                   "kurulu_surum": "1.2.0", "yeni": False, "is": {"durum": "yok"}}})
        code, out, _ = run(["guncelle"], current)
        self.assertEqual((code, current.posts), (0, []))
        self.assertIn("Güncel: 1.2.0", out, "a build newer than GitHub's is not an update")
        newer = FakeKonsol({"/api/konsol/guncelleme?yenile=1": {"kurulu": "v2-252", "son": "v2-253", "commit": "b" * 40, "yeni": True, "is": {"durum": "yok"}}},
                           {"/api/konsol/guncelleme": {"surum": "v2-253"}})
        with patch.object(obhut.sys.stdin, "isatty", return_value=False):
            code, _, err = run(["guncelle"], newer)
        self.assertEqual((code, newer.posts), (1, []))
        self.assertIn("--evet", err)
        self.assertEqual(run(["guncelle", "--evet"], newer)[0], 0)
        self.assertEqual(newer.posts, [("/api/konsol/guncelleme", {"surum": "v2-253", "commit": "b" * 40})])

    def test_only_root_runs_it(self):
        konsol = FakeKonsol({})
        code, _, err = run(["durum"], konsol, root=False)
        self.assertEqual(code, 2)
        self.assertIn("sudo obhut durum", err)

    def test_it_reads_the_installed_state_only(self):
        # Rebuild phase 6: no hidden --state; obhut reads the installer's state.env and nothing else.
        konsol = FakeKonsol({"/api/konsol/bekleyen": {"bekleyen": None}})
        with patch.object(obhut, "read_env", return_value={}) as read, patch.object(obhut, "Konsol", return_value=konsol), \
             patch.object(obhut.os, "geteuid", return_value=0), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(obhut.main(["geri-al"]), 0)
        read.assert_called_once_with("/etc/master-stack/state.env")
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
            obhut.parser().parse_args(["--state", "/tmp/state.env", "durum"])


class PublicNameTests(unittest.TestCase):
    """DD-305: `obhut genel-ad` writes the name into config.env only when it points at this server."""

    def setUp(self):
        self.dir = Path(tempfile.mkdtemp())
        self.config = self.dir / "config.env"
        self.config.write_text("LOCAL_DOMAIN=ev\nTIMEZONE=Europe/Berlin\n")
        self.env = {"CONFIG_FILE": str(self.config), "WAN_IPV4": "203.0.113.7", "RUNTIME_DIR": str(self.dir)}

    def genel_ad(self, argv, found=("203.0.113.7",)):
        def env(path):
            return self.env if path == obhut.STATE else dict(
                line.split("=", 1) for line in Path(path).read_text().splitlines() if "=" in line)
        out, err = io.StringIO(), io.StringIO()
        with patch.object(obhut, "read_env", side_effect=env), patch.object(obhut, "Konsol"), \
             patch.object(master_tunel, "resolve4", return_value=list(found)), \
             patch.object(obhut.subprocess, "run", return_value=types.SimpleNamespace(returncode=0, stdout="tunnel.example.com\t1\n", stderr="")) as systemctl, patch.object(obhut, "run_tool", return_value=0) as tool, \
             patch.object(obhut.os, "geteuid", return_value=0), contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = obhut.main(["genel-ad", *argv])
        return code, out.getvalue() + err.getvalue(), systemctl, tool

    def test_a_name_that_points_here_is_written_and_applied(self):
        code, out, systemctl, tool = self.genel_ad(["Tunnel.Example.com."])
        self.assertEqual(code, 0, out)
        self.assertEqual(self.config.read_text(), "LOCAL_DOMAIN=ev\nTIMEZONE=Europe/Berlin\nGENEL_AD=tunnel.example.com\n")
        self.assertEqual(self.config.stat().st_mode & 0o777, 0o600)
        calls = [c.args[0] for c in systemctl.call_args_list]
        self.assertEqual(calls[0], ["systemctl", "restart", "master-tunel.service"])
        self.assertEqual(calls[1][1:], ["endpoint"])
        self.assertIn("1 profilin uç noktası", out)
        code, out, _, _ = self.genel_ad([])
        self.assertIn("Genel ad: tunnel.example.com", out)
        self.assertEqual(self.genel_ad(["--kaldir"])[0], 0)
        self.assertEqual(self.config.read_text(), "LOCAL_DOMAIN=ev\nTIMEZONE=Europe/Berlin\n")

    def test_a_name_elsewhere_or_malformed_is_refused_unchanged(self):
        before = self.config.read_text()
        for argv, found in ((["tunnel.example.com"], ("198.51.100.1",)), (["tunnel.example.com"], ()),
                            (["x-.example.com"], ("203.0.113.7",)), (["localhost"], ("203.0.113.7",))):
            code, out, systemctl, tool = self.genel_ad(argv, found)
            self.assertEqual(code, 1, argv)
            systemctl.assert_not_called()
        self.assertIn("A kaydını 203.0.113.7", self.genel_ad(["tunnel.example.com"], ())[1])
        self.assertEqual(self.config.read_text(), before)


class BackupCommandTests(unittest.TestCase):
    """DD-306: the passphrase comes from the terminal only, twice for a backup; a refused restore changes nothing."""

    def test_the_passphrase_is_asked_on_a_terminal_and_twice(self):
        with patch.object(obhut.sys.stdin, "isatty", return_value=False):
            code, out, _ = run(["yedek"], FakeKonsol({}))
        self.assertEqual(code, 1)
        self.assertIn("terminal", out + _)
        import master_yedek
        with patch.object(obhut.sys.stdin, "isatty", return_value=True), \
             patch.object(obhut.getpass, "getpass", side_effect=["bir-uzun-parola", "baska-uzun-parola"]), \
             patch.object(master_yedek, "yedek") as backup:
            code, _, err = run(["yedek"], FakeKonsol({}))
        self.assertEqual(code, 1)
        self.assertIn("Parolalar aynı değil", err)
        backup.assert_not_called()

    def test_a_restore_the_operator_declines_runs_no_installer(self):
        import master_yedek
        with patch.object(obhut.sys.stdin, "isatty", return_value=True), \
             patch.object(obhut.getpass, "getpass", return_value="bir-uzun-parola"), \
             patch.object(master_yedek, "geri_yukle", return_value=None), \
             patch.object(obhut.subprocess, "call") as installer:
            code, out, _ = run(["geri-yukle", "/tmp/x.tar.zst.gpg"], FakeKonsol({}))
        self.assertEqual(code, 0)
        self.assertIn("Vazgeçildi", out)
        installer.assert_not_called()


class SocketTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="obhut-socket-")
        self.addCleanup(temp.cleanup)
        root = Path(temp.name).resolve()
        state = root / "state.env"
        state.write_text("SERVER_ROOT=%s\nLOCAL_DOMAIN=test\nV2_VERSION=test\nWAN_INTERFACE=eth0\n" % root)
        self.p = test_resources.panel.Panel(types.SimpleNamespace(state=str(state)))

        class Handler(test_resources.panel.Handler):
            def log_message(self, *_args):
                pass
        Handler.panel = self.p
        _server, self.sock = test_resources.start_unix(self, Handler)

    def test_the_client_speaks_to_the_real_backend_as_its_local_caller(self):
        konsol = obhut.Konsol({"PANEL_SOCKET": self.sock, "LOCAL_DOMAIN": "test"})
        self.assertEqual(konsol.get("/api/konsol/kaynaklar")["domain"], "test")
        with self.assertRaises(obhut.ObhutError) as caught:
            konsol.post("/api/konsol/guncelleme", {"x": 1})
        self.assertIn("İstek biçimi geçersiz", str(caught.exception))
        # Another Host is refused by the backend's gate, and a missing socket is a plain error.
        with self.assertRaises(obhut.ObhutError):
            obhut.Konsol({"PANEL_SOCKET": self.sock, "LOCAL_DOMAIN": "baska"}).get("/api/konsol/kaynaklar")
        with self.assertRaises(obhut.ObhutError) as caught:
            obhut.Konsol({"PANEL_SOCKET": self.sock + ".yok", "LOCAL_DOMAIN": "test"}).get("/api/konsol/kaynaklar")
        self.assertIn("ulaşılamadı", str(caught.exception))


if __name__ == "__main__":
    unittest.main()
