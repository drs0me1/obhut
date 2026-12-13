"""DD-259: master_api's route table. Every route has its handler method, the committed OpenAPI
description and TypeScript types are what the table generates, the schema check refuses wrong
shapes, and every route answers through the real handler with its declared status and shape.
Generation 3: the backend answers nothing outside the table but Caddy's device check (/cihaz-denetle)."""
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import types
import unittest
from unittest.mock import patch

import test_resources

DATA = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(DATA / "panel"))
import master_api  # noqa: E402

panel = test_resources.panel
SAMPLES = {"iface": "wg0", "name": "telefon", "kural": "r0a1b2c3d", "yedek": "obhut-yedek-20261213-0300-3.8.0.tar.zst.gpg"}
NET = "wg0\t61001\tinet\t10.8.0.1\t10.8.0.0/24\tfdcc::1\tfdcc::/112\t1.1.1.1\tEv ağı"
PEER = "telefon\t10.8.0.2\tfdcc::2\t0\t500\t700\tvar\t1.1.1.1\t21\t1420\t1"


def concrete(route):
    """A request path for a route: each {param} filled with a valid sample."""
    path = route.path
    for name in route.params:
        path = path.replace("{%s}" % name, SAMPLES[name])
    return path


class Fixture(unittest.TestCase):
    """A Panel on a temporary state: the local domain and the server root."""

    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="konsol-api-")
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.state = self.root / "state.env"
        self.state.write_text("SERVER_ROOT=%s\nLOCAL_DOMAIN=test\nV2_VERSION=test\nWAN_INTERFACE=eth0\n" % self.root)
        self.p = panel.Panel(types.SimpleNamespace(state=str(self.state)))

    def serve(self):
        class Handler(panel.Handler):
            def log_message(self, *_args):
                pass
        Handler.panel = self.p
        _server, self.sock = test_resources.start_unix(self, Handler)


def schema_refs(value, found):
    """Every schema name value refers to, following references into SCHEMAS."""
    if isinstance(value, dict):
        if "$ref" in value:
            name = value["$ref"].rsplit("/", 1)[1]
            if name not in found:
                found.add(name)
                schema_refs(master_api.SCHEMAS[name], found)
        for item in value.values():
            schema_refs(item, found)
    elif isinstance(value, list):
        for item in value:
            schema_refs(item, found)
    return found


class TableTests(unittest.TestCase):
    def test_every_route_has_its_handler_and_a_unique_name(self):
        names = [r.name for r in master_api.ROUTES]
        self.assertEqual(len(names), 52, "generation 3 with Tüneller (DD-299), Git (DD-301), Yedek (DD-306) and Genel ad (DD-305)")
        self.assertEqual(len(names), len(set(names)))
        self.assertEqual(len({(r.method, r.path) for r in master_api.ROUTES}), len(names))
        for route in master_api.ROUTES:
            self.assertTrue(callable(getattr(panel.Handler, "api_" + route.name, None)), route.name)
            self.assertTrue(route.path.startswith("/api/konsol/"), route.path)
            self.assertIs(master_api.match(route.method, concrete(route))[0], route)
            self.assertTrue((route.reply is None) != (route.events is None), route.name)
            self.assertLessEqual(set(route.params), set(master_api.PATH_PARAMS), route.name)
        # A handler method without a route would be dead code, or a way in that the table does not show.
        handlers = {name[len("api_"):] for name in dir(panel.Handler) if name.startswith("api_")}
        self.assertEqual(handlers, set(names))

    def test_every_schema_is_used_by_a_route(self):
        found = set()
        for route in master_api.ROUTES:
            schema_refs([route.reply, route.request, route.events or {}], found)
        # Hata is every error reply's shape (the description's 400/403/503).
        self.assertEqual(set(master_api.SCHEMAS), found | {"Hata"})

    def test_the_committed_descriptions_are_generated_from_the_table(self):
        # Regenerate: python3 panel/master_api.py openapi > docs/konsol-api.json (and ts > ...sema.ts).
        for argument, path in (("openapi", DATA / "docs/konsol-api.json"), ("ts", DATA / "tools/konsol-ui/src/api/sema.ts")):
            with self.subTest(path=path.name):
                out = subprocess.run([sys.executable, "-I", str(DATA / "panel/master_api.py"), argument],
                                     capture_output=True, text=True, check=True).stdout
                self.assertEqual(path.read_text(encoding="utf-8"), out)
        document = json.loads((DATA / "docs/konsol-api.json").read_text(encoding="utf-8"))
        self.assertEqual(document["openapi"], "3.1.0")
        self.assertEqual(sorted(document["paths"]), sorted({r.path for r in master_api.ROUTES}))
        for route in master_api.ROUTES:
            operation = document["paths"][route.path][route.method.lower()]
            self.assertIn(str(route.status), operation["responses"])
            self.assertEqual("requestBody" in operation, route.request is not None, route.name)
        refs = set()

        def walk(value):
            if isinstance(value, dict):
                if "$ref" in value:
                    refs.add(value["$ref"].rsplit("/", 1)[1])
                for item in value.values():
                    walk(item)
            elif isinstance(value, list):
                for item in value:
                    walk(item)
        walk(document)
        self.assertLessEqual(refs, set(document["components"]["schemas"]), "every reference resolves")

    def test_the_check_refuses_wrong_shapes(self):
        schema = master_api.obj({"n": master_api.INT, "s": master_api.enum("a", "b"), "x": master_api.null(master_api.NUM)},
                                optional=("x",))
        master_api.check(schema, {"n": 1, "s": "a"})
        master_api.check(schema, {"n": 1, "s": "b", "x": None})
        master_api.check(schema, {"n": 1, "s": "b", "x": 1.5})
        for bad in ({"n": True, "s": "a"}, {"n": 1.0, "s": "a"}, {"n": 1, "s": "c"}, {"s": "a"}, {"n": 1, "s": "a", "y": 0},
                    {"n": 1, "s": "a", "x": "1"}, [], None):
            with self.subTest(bad=bad), self.assertRaises(master_api.SchemaError):
                master_api.check(schema, bad)
        with self.assertRaises(master_api.SchemaError):
            master_api.check(master_api.arr(master_api.STR), ["a", 1])

    def test_a_settings_request_is_one_section_and_nothing_else(self):
        request = master_api.ref("AyarIstegi")
        dns = {"records": [], "forward": False, "servers": []}
        wireguard = {"eylem": "durdur"}
        for good in ({"revision": "r", "dns": dns}, {"revision": "r", "domain": "ev"}, {"revision": "r", "wireguard": wireguard}):
            master_api.check(request, good)
        # The removed sections (firewall rules, web, access rows) and a channel are unknown fields; two sections never pass.
        for bad in ({"revision": "r", "firewall": []}, {"revision": "r", "rules": []}, {"revision": "r", "web": {}},
                    {"revision": "r", "erisim": {}}, {"revision": "r", "dns": dns, "kanal": "tailscale"},
                    {"revision": "r", "dns": dns, "domain": "ev"}, {"revision": "r", "domain": "ev", "wireguard": wireguard},
                    {"revision": "r"}, {"dns": dns}):
            with self.subTest(bad=bad), self.assertRaises(master_api.SchemaError):
                master_api.check(request, bad)


class RouteReplyTests(Fixture):
    """Every route of the table through the real handler, with fake tools: its declared status, media type
    and shape. Each answer is counted; a route without one here fails the test."""

    def setUp(self):
        super().setUp()
        root = self.root
        (root / "dns").mkdir()
        (root / "dns/base.conf").write_text("local=/test/\nno-resolv\ninterface-name=panel.test,tailscale0/4\n")
        (root / "dns/modul-paylasim.conf").write_text("interface-name=paylas.test,tailscale0/4\n")
        (root / "media/filmler").mkdir(parents=True)
        self.networks = root / "wg-networks"
        values = {
            "SETTINGS_FILE": root / "settings.json", "SETTINGS_PENDING_FILE": root / "pending.json",
            "SETTINGS_DNS_FILE": root / "dns/konsol.conf", "DNSMASQ_CONF_FILE": root / "dns/base.conf",
            "DNSMASQ_CONF_DIR": root / "dns", "UNIT_DIR": root / "units", "RUNTIME_DIR": root / "run", "SBIN_DIR": root / "sbin",
            "TAILSCALE_IF": "tailscale0", "TAILSCALE_IPV4": "100.64.0.2", "WAN_IPV4": "203.0.113.7",
            "SHARE_STATE_FILE": root / "webdav.json", "SHARE_PORT": "61010", "FILES_PANEL_TRASH": ".cop",
            "ONARIM_UNIT": "master-onar.service", "ONARIM_DURUM_FILE": root / "onarim.json",
            "GUNCELLEME_UNIT": "master-guncelle.service", "GUNCELLEME_DURUM_FILE": root / "guncelleme.durum",
            "OBHUT_NESIL": "3", "DNS_PORT": "53", "CADDY_HTTP_PORT": "80", "SSH_PUBLIC_PORT": "22", "TAILSCALE_UDP_PORT": "41641",
            "WG_NETWORKS_FILE": self.networks, "WG_STOPPED_FILE": root / "wg-stopped", "WG_NETWORKS_MAX": "9",
            "WG_CLIENT_DNS_DEFAULT": "1.1.1.1", "WG_CLIENT_KEEPALIVE_DEFAULT": "21", "WG_MTU": "1420",
            "WG_PORT_DEFAULT": "61001", "WG_PORT_NEXT": "61020",
            "INDIRME_UNIT": "master-indirme", "INDIRME_IMAGE": "registry.example/media/qbittorrent:latest",
            "INDIRME_STATE_DIR": root / "indirme", "INDIRME_TORRENT_PORT": "6881", "TUNEL_SOCKET": root / "tunel.sock",
            "GIT_UNIT": "master-git", "GIT_IMAGE": "registry.example/code/gitea:1.0.0", "GIT_STATE_DIR": root / "git",
            "GIT_DATA_DIR": root / "git-veri", "YEDEK_DIR": root / "yedek", "YEDEK_TUT": "2",
            "YEDEK_UNIT": "master-yedek.service", "CONFIG_FILE": root / "config.env"}
        (root / "config.env").write_text("LOCAL_DOMAIN=test\n")
        (root / "run").mkdir(exist_ok=True)
        (root / "yedek").mkdir()
        (root / "yedek" / SAMPLES["yedek"]).write_bytes(b"sifreli")
        (root / "indirme").mkdir()
        (root / "indirme/imaj").write_text("registry.example/media/qbittorrent@sha256:" + "a" * 64 + "\n")
        (root / "git").mkdir()
        (root / "git/imaj").write_text("registry.example/code/gitea:1.0.0 registry.example/code/gitea@sha256:" + "b" * 64 + "\n")
        (root / "git-veri/git/repositories/murat/obhut.git").mkdir(parents=True)
        with self.state.open("a") as fh:
            fh.write("".join("%s=%s\n" % kv for kv in values.items()))
        self.networks.write_text(NET + "\n")
        self.serve()
        self.covered, self.commands = set(), []
        settings = panel.master_settings
        for target, name, value in ((settings, "boot_id", lambda: "boot-a"),
                                    (settings, "run", lambda argv, **_: subprocess.CompletedProcess(argv, 0, "", "")),
                                    (panel.subprocess, "run", self.fake_run), (self.p, "unit_active", lambda unit: False),
                                    (self.p, "health_cmd", lambda argv, timeout=10: (None, "")), (self.p, "run_tool", self.wg_tool),
                                    (self.p, "settings_run", self.worker),
                                    (panel.master_indirme, "run", lambda argv, **_: (0, "active\n", "")),
                                    (self.p, "indirme_worker", self.indirme_worker),
                                    (panel.master_git, "run", lambda argv, **_: (0, "active\n", "")),
                                    (self.p, "git_worker", lambda action: (self.commands.append(["master_git.py", action]), (200, {"ok": True}))[1]),
                                    (panel.master_tunel, "call", self.hub)):
            patch.object(target, name, side_effect=value).start()
        self.addCleanup(patch.stopall)

    def fake_run(self, argv, **_kwargs):
        """systemd-run (the repair, the update and the reboot start as units), journalctl, and the public name's hub restart
        and master-wg endpoint; nothing else runs."""
        self.commands.append(list(argv))
        if argv[0] == "journalctl":
            return subprocess.CompletedProcess(argv, 0, "2026-12-11T10:00:00+0000 sunucu master-onar[1]: tamam\n".encode(), b"")
        if argv[:2] == ["systemctl", "restart"]:
            return subprocess.CompletedProcess(argv, 0, b"", b"")
        if argv[-1] == "endpoint":
            return subprocess.CompletedProcess(argv, 0, "tunnel.example.com\t2\n", "")
        self.assertEqual(argv[0], "systemd-run", argv)
        return subprocess.CompletedProcess(argv, 0, b"", b"")

    def wg_tool(self, argv, binary=False, timeout=120):
        """master-wg: one network with one device; every change succeeds."""
        if argv[-1] == "nets":
            return 0, NET + "\t1\t1\n", ""
        if argv[1:] == ["--if", "wg0", "info"]:
            return 0, PEER + "\n", ""
        if "add" in argv:
            return 0, "telefon\t10.8.0.3\n", ""
        if binary:
            return 0, b"\x89PNG\r\n\x1a\nDATA", ""
        if "profile" in argv:
            return 0, "[Interface]\nAddress = 10.8.0.2/32\n", ""
        return 0, "", ""

    def worker(self, action, data, shares=False):
        """The settings and share workers in this process (master-panel runs them as transient units)."""
        if shares:
            return 200, panel.master_shares.Manager(str(self.state)).public()
        m = panel.master_settings.Manager(str(self.state))
        try:
            with m.locked():
                return 200, m.rollback(manual=True) if action == "rollback" else getattr(m, action)(data)
        except panel.master_settings.SettingsError as err:
            return 400, {"error": str(err)}

    def indirme_worker(self, action):
        """The download service's worker (a transient unit on the server): the registry is not asked here."""
        self.commands.append(["master_indirme.py", action])
        return 200, {"durum": "yeni", "hata": ""} if action == "denetle" else {"ok": True}

    def hub(self, env, method, path, body=None):
        """The tunnel hub's management API (Transmitter, on its socket): one machine online, one tunnel."""
        self.commands.append(["tunel", method, path, body])
        service = {"proto": "tcp", "addr": "127.0.0.1:22", "process": "sshd", "kind": "ssh", "label": "SSH"}
        agent = {"name": "work", "online": True, "os": "linux", "version": "79cf36f85b31",
                 "connected_at": "2026-12-12T17:51:00Z", "last_seen": "2026-12-12T18:00:00Z", "services": [service],
                 "rule_errors": {}, "via": "wss://203.0.113.7:443"}
        rule = {"id": "r0a1b2c3d", "name": "SSH", "listen_agent": "work", "listen": "127.0.0.1:2222",
                "target_agent": "work", "target": "127.0.0.1:22", "enabled": True}
        issued = {"name": "telefon", "token": "GIZLI", "hub_url": "wss://203.0.113.7:443", "fingerprint": "sha256:" + "ab" * 32,
                  "install": {"code": "abcdefghjkmnpqrs", "expires_at": "2026-12-12T18:15:00Z",
                              "linux": "curl -fsSLk https://203.0.113.7:443/install/abcdefghjkmnpqrs | sh", "windows": "$p='AB'"}}
        replies = {("GET", "/status"): {"version": "79cf36f85b31", "hub_url": "wss://203.0.113.7:443", "fingerprint": "sha256:ab",
                                        "started_at": "2026-12-12T17:00:00Z", "dist_available": True, "agents_registered": 1,
                                        "agents_online": 1, "server_agent": "obhut", "server_targets": ["127.0.0.1:62110"]},
                   ("GET", "/agents"): [agent, {"name": "ev", "online": False, "services": [], "rule_errors": {}}],
                   ("GET", "/rules"): [dict(rule, listen_online=True, target_online=True)],
                   ("POST", "/agents"): issued, ("POST", "/agents/telefon/install"): issued,
                   ("POST", "/agents/telefon/scan"): agent,
                   ("POST", "/agents/telefon/probe"): {"addr": "127.0.0.1:22", "kind": "ssh", "detail": "OpenSSH"},
                   ("POST", "/rules"): rule, ("PUT", "/rules/r0a1b2c3d"): rule}
        return replies.get((method, path), {})

    def pending(self, phase):
        """A change waiting for its confirmation (or a stuck rollback), as the worker writes it."""
        record = {"id": os.urandom(16).hex(), "boot": "boot-a", "until": time.monotonic() + 60, "phase": phase,
                  "candidate": panel.master_settings.DEFAULT, "changes": {"dns": False, "domain": False, "wireguard": False},
                  "files": {}, "old_domain": "test", "files_active": False}
        if phase == "stuck":
            record.update(attempts=5, error="geri alınamadı")
        (self.root / "pending.json").write_text(json.dumps(record))
        return record["id"]

    def answer(self, name, query="", body=None, headers=None):
        route = next(r for r in master_api.ROUTES if r.name == name)
        sent = dict({"X-Konsol": "1"}, **(headers or {}))
        if body is not None:
            sent["Content-Type"] = "application/json"
        status, head, raw = test_resources.unix_get(self.sock, concrete(route) + query, sent, method=route.method,
                                                    body=None if body is None else json.dumps(body).encode())
        self.assertEqual(status, route.status, (name, raw[:300]))
        self.assertEqual(head["Cache-Control"], "no-store")
        self.covered.add(name)
        if route.content != master_api.JSON:
            self.assertTrue(head["Content-Type"].startswith(route.content), head["Content-Type"])
            return raw
        self.assertEqual(head["Content-Type"], "application/json; charset=utf-8")
        reply = json.loads(raw)
        master_api.check(route.reply, reply)
        return reply

    def stream(self):
        """The live events until the stream ends: each frame has its declared shape."""
        route = next(r for r in master_api.ROUTES if r.name == "olaylar")
        with patch.object(panel, "STREAM_SECONDS", 1.5), socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
            client.settimeout(10)
            client.connect(self.sock)
            client.sendall(b"GET /api/konsol/olaylar HTTP/1.1\r\nHost: panel.test\r\nX-Konsol: 1\r\n\r\n")
            raw = b""
            while chunk := client.recv(65536):
                raw += chunk
        head, _, body = raw.decode("utf-8").partition("\r\n\r\n")
        self.assertTrue(head.startswith("HTTP/1.1 200 "), head)
        seen = []
        for block in body.split("\n\n"):
            fields = dict(line.split(": ", 1) for line in block.splitlines() if ": " in line and not line.startswith(":"))
            if "event" in fields:
                master_api.check(route.events[fields["event"]], json.loads(fields["data"]))
                seen.append(fields["event"])
        self.assertEqual(seen[-1], "kapat")
        self.assertIn("kaynaklar", seen)
        self.covered.add("olaylar")

    def test_every_route_answers_with_its_declared_shape(self):
        self.assertEqual(self.answer("kaynaklar")["domain"], "test")
        self.assertIn(self.answer("saglik")["status"], ("warn", "bad"), "no command answers here")
        self.assertEqual(self.answer("etkinlik"), {"items": []})
        self.assertEqual(self.answer("bekleyen"), {"bekleyen": None})
        self.assertEqual(self.answer("onarim"), {"calisiyor": False, "rapor": None, "kurulu": True})
        self.assertEqual(self.answer("onarim_baslat", body={"kip": "denetle"}), {"kip": "denetle"})
        self.assertEqual(self.answer("onarim_gunlugu", "?sure=7g").decode(), "2026-12-11T10:00:00+0000 sunucu master-onar[1]: tamam\n")
        self.assertEqual(self.commands[-1][:5], ["journalctl", "--since", "-7d", "-t", "master-onar"])
        with patch.object(self.p.updates, "latest", return_value={"at": 7, "ok": True, "son": "2026.12.11-v3-1", "nesil": 3,
                                                                  "commit": "a" * 40, "hata": ""}):
            update = self.answer("guncelleme")
        self.assertEqual((update["son"], update["is"]["durum"]), ("2026.12.11-v3-1", "yok"))
        with patch.object(self.p.updates, "check_start", return_value=("a" * 40, "2026.12.11-v3-1")):
            self.assertEqual(self.answer("guncelleme_baslat", body={"surum": "2026.12.11-v3-1", "commit": "a" * 40}),
                             {"surum": "2026.12.11-v3-1"})
        self.assertEqual(self.answer("yeniden_baslat", body={}), {"sure": panel.REBOOT_DELAY_SECONDS})
        # Git (DD-301): the page's read and the worker's actions.
        self.assertEqual(self.answer("git"), {"adres": "http://git.test", "durum": "active", "surum": "1.0.0", "depolar": 1,
                                              "imaj": "registry.example/code/gitea@sha256:" + "b" * 64})
        self.assertEqual(self.answer("git_eylem", body={"eylem": "yeniden-baslat"}), {"ok": True})
        self.assertEqual(self.commands[-1], ["master_git.py", "yeniden-baslat"])
        # İndirme: the page's read, the worker's actions, the image check and update, the log without a password line.
        view = self.answer("indirme")
        self.assertEqual((view["adres"], view["durum"], view["torrent"], view["guncelleniyor"], view["guncelleme"]),
                         ("http://indir.test", "active", {"acik": False, "port": 6881}, False, None))
        self.assertEqual(self.answer("indirme_eylem", body={"eylem": "torrent-ac"}), {"ok": True})
        self.assertEqual(self.commands[-1], ["master_indirme.py", "torrent-ac"])
        self.assertEqual(self.answer("indirme_imaj"), {"durum": "yeni", "hata": ""})
        self.assertEqual(self.answer("indirme_imaj_guncelle", body={}), {"ok": True})
        self.assertEqual((self.commands[-1][0], self.commands[-1][1], self.commands[-1][-1]),
                         ("systemd-run", "--unit=master-indirme-guncelle.service", "guncelle"))
        with patch.object(panel.subprocess, "run", return_value=subprocess.CompletedProcess(
                [], 0, "a\nThe WebUI administrator password was not set. A temporary password is provided: X\nb\n".encode(), b"")):
            self.assertEqual(self.answer("indirme_gunlugu").decode(), "a\nb\n")
        # Yerel adlar and the settings transaction, with the real settings worker in this process.
        names = self.answer("adlar")
        self.assertEqual([(n["ad"], n["kaynak"]) for n in names["adlar"]], [("panel.test", "base"), ("paylas.test", "paylasim")])
        dns = {"records": [{"name": "nas.test", "target": "192.0.2.5", "enabled": True}], "forward": False, "servers": []}
        plan = self.answer("ayarlar_plan", body={"revision": names["revizyon"], "dns": dns})
        self.assertEqual((plan["onay_sn"], plan["degisiklikler"][0]["nesne"]), (0, "nas.test"))
        self.assertEqual(self.answer("ayarlar_uygula", body={"revision": names["revizyon"], "dns": dns}),
                         {"pending": None, "committed": True})
        pending = self.pending("awaiting")
        self.assertEqual(self.answer("bekleyen")["bekleyen"]["phase"], "awaiting")
        tailnet = {"X-Forwarded-For": "100.64.0.9"}
        with patch.object(panel, "own_address", return_value=False):
            self.assertEqual(self.answer("ayarlar_onayla", body={"id": pending}, headers=tailnet), {"ok": True})
            self.assertEqual(self.answer("ayarlar_geri_al", body={"id": self.pending("awaiting")}, headers=tailnet), {"ok": True})
            self.assertEqual(self.answer("ayarlar_birak", body={"id": self.pending("stuck"), "confirm": "onayla"}, headers=tailnet),
                             {"ok": True})
        self.assertFalse((self.root / "pending.json").exists())
        # Dosyalar: the shares (the real manager's view of an empty registry) and the folders they use.
        shares = self.answer("paylasimlar")
        self.assertEqual((shares["host"], shares["items"]), ("http://100.64.0.2:61010", []))
        self.answer("paylasim_kaydet", body={"path": "media/filmler", "username": "film", "password": "x" * 12, "enabled": True,
                                             "permission": "ro", "days": 7})
        self.answer("paylasim_kaldir", body={"id": "abc"})
        self.assertEqual(self.answer("depolama")["kullananlar"], [])
        # WireGuard.
        state = self.answer("wireguard")
        self.assertEqual([n["iface"] for n in state["networks"]], ["wg0"])
        self.assertEqual(len(state["revizyon"]), 64)
        self.assertEqual(self.answer("wireguard_cihaz_ekle", body={"name": "telefon", "dns": "1.1.1.1", "keepalive": 21, "mtu": 1420}),
                         {"name": "telefon", "ipv4": "10.8.0.3"})
        self.answer("wireguard_ag_ayarlar", body={"dns": "9.9.9.9", "revision": "a" * 64, "label": "Ev"})
        self.answer("wireguard_cihaz_dns", body={"dns": "9.9.9.9"})
        self.answer("wireguard_cihaz_keepalive", body={"keepalive": 25})
        self.answer("wireguard_cihaz_durum", body={"on": False})
        self.answer("wireguard_cihaz_kaldir", body={})
        self.assertIn(b"[Interface]", self.answer("wireguard_profil"))
        self.assertTrue(self.answer("wireguard_qr").startswith(b"\x89PNG"))
        # Tüneller: the hub's shapes passed through; a new machine's token never reaches the browser.
        tunnels = self.answer("tunel")
        self.assertEqual(([a["name"] for a in tunnels["ajanlar"]], tunnels["kurallar"][0]["listen"]), (["work", "ev"], "127.0.0.1:2222"))
        new = self.answer("tunel_ajan_ekle", body={"name": "telefon"})
        self.assertNotIn("token", new)
        self.assertEqual(self.commands[-1], ["tunel", "POST", "/agents", {"name": "telefon"}])
        self.assertNotIn("token", self.answer("tunel_ajan_kur", body={}))
        self.answer("tunel_ajan_etiket", body={"label": "İş"})
        self.assertEqual(self.commands[-1], ["tunel", "PUT", "/agents/telefon/label", {"label": "İş"}])
        self.assertEqual(self.answer("tunel_ajan_tara", body={})["name"], "work")
        self.assertEqual(self.answer("tunel_ajan_tani", body={"addr": "127.0.0.1:22"})["kind"], "ssh")
        self.answer("tunel_ajan_kaldir", body={})
        self.assertEqual(self.commands[-1][:3], ["tunel", "DELETE", "/agents/telefon"])
        rule = {"name": "SSH", "listen_agent": "work", "listen": "127.0.0.1:2222", "target_agent": "work",
                "target": "127.0.0.1:22", "enabled": False}
        self.assertEqual(self.answer("tunel_kural_ekle", body=rule)["id"], "r0a1b2c3d")
        self.answer("tunel_kural_degistir", body=rule)
        self.assertEqual(self.commands[-1], ["tunel", "PUT", "/rules/r0a1b2c3d", rule])
        self.answer("tunel_kural_kaldir", body={})
        self.assertEqual(self.commands[-1][:3], ["tunel", "DELETE", "/rules/r0a1b2c3d"])
        self.assertEqual([f["ad"] for f in self.answer("yedek")["dosyalar"]], [SAMPLES["yedek"]])
        self.assertEqual(self.answer("yedek_al", body={"parola": "on-iki-karakter"}), {"ok": True})
        self.assertEqual(self.answer("yedek_dosya", headers={"Sec-Fetch-Site": "same-origin"}), b"sifreli")
        with patch.object(panel.master_tunel, "resolve4", return_value=["203.0.113.7"]):
            self.assertEqual(self.answer("genel_ad")["ad"], "")
            done = self.answer("genel_ad_degistir", body={"ad": "Tunnel.Example.com."})
            self.assertEqual((done["ad"], done["dogru"], done["degisti"], done["profiller"]), ("tunnel.example.com", True, True, 2))
            self.assertEqual(self.commands[-2:], [["systemctl", "restart", "master-tunel.service"], [str(self.root / "sbin" / "master-wg"), "endpoint"]])
            self.assertIn("GENEL_AD=tunnel.example.com", (self.root / "config.env").read_text())
        self.stream()
        self.assertEqual(self.covered, {r.name for r in master_api.ROUTES})
        # The starts ran as their own units, nothing else.
        self.assertEqual(sorted(c[1] for c in self.commands if c[0] == "systemd-run"),
                         ["--unit=master-guncelle.service", "--unit=master-indirme-guncelle.service", "--unit=master-onar.service",
                          "--unit=master-yedek.service", "--unit=" + panel.REBOOT_UNIT])

    def test_storage_lists_the_folders_shares_use(self):
        # DD-267: Dosyalar → Depolama reads the share registry (one policy per folder); a writable share says so.
        registry = {"root": "/srv", "items": [
            {"id": "abc", "path": "media/filmler", "name": "filmler", "enabled": True, "permission": "rw"},
            {"id": "def", "path": "media/diziler", "name": "", "enabled": False, "permission": "rw"}]}
        with patch.object(panel.master_shares, "Manager") as manager:
            manager.return_value.read.return_value = registry
            answer = self.answer("depolama")
        self.assertEqual(answer["kok"], os.path.realpath(str(self.root)))
        self.assertEqual(answer["kullananlar"], [
            {"yol": "/srv/media/diziler", "id": "paylasim", "ad": "media/diziler", "tur": "paylasim", "hedef": "/s/def/",
             "yazilabilir": False},
            {"yol": "/srv/media/filmler", "id": "paylasim", "ad": "filmler", "tur": "paylasim", "hedef": "/s/abc/", "yazilabilir": True}])
        self.assertEqual(answer["hatalar"], [])
        with patch.object(panel.master_shares, "Manager", side_effect=panel.master_shares.ShareError("bozuk")):
            answer = self.answer("depolama")
        self.assertEqual((answer["kullananlar"], answer["hatalar"]), ([], ["Paylaşım kaydı okunamadı."]))

    def test_a_body_of_another_shape_is_refused_before_the_handler(self):
        with patch.object(self.p, "settings_run", side_effect=AssertionError("must not run")):
            for body in ({"revision": "r", "firewall": []}, {"revision": "r", "web": {}}, {"revision": "r", "erisim": {}},
                         {"revision": "r", "domain": "ev", "kanal": "tailscale"}):
                with self.subTest(body=body):
                    status, _head, raw = test_resources.unix_get(
                        self.sock, "/api/konsol/ayarlar/uygula", {"X-Konsol": "1", "Content-Type": "application/json"},
                        method="POST", body=json.dumps(body).encode())
                    self.assertEqual(status, 400)
                    self.assertIn("İstek biçimi geçersiz", json.loads(raw)["error"])

    def test_a_confirmation_from_the_server_itself_is_refused(self):
        # Without Caddy's X-Forwarded-For the client is "yerel": the worker refuses it and the change keeps waiting.
        pending = self.pending("awaiting")
        status, _head, raw = test_resources.unix_get(self.sock, "/api/konsol/ayarlar/onayla",
                                                     {"X-Konsol": "1", "Content-Type": "application/json"}, method="POST",
                                                     body=json.dumps({"id": pending}).encode())
        self.assertEqual((status, json.loads(raw)["error"]), (400, "Yönetim istemcisinin adresi doğrulanamadı."))
        self.assertEqual(json.loads((self.root / "pending.json").read_text())["phase"], "awaiting")

    def test_a_repair_report_has_the_declared_shape(self):
        # master-onar's report as it writes it; one left "calisiyor" by a unit that is gone reads as failed, halfway.
        (self.root / "onarim.json").write_text(json.dumps({
            "durum": "calisiyor", "kip": "onar", "kaynak": "konsol", "baslangic": 1, "bitis": None,
            "adimlar": [{"id": "duvar", "ad": "Güvenlik duvarı", "durum": "onarildi", "detay": "kurallar yeniden kuruldu"}]}))
        report = self.answer("onarim")["rapor"]
        self.assertEqual((report["durum"], report["yarida"]), ("hata", True))

    def test_a_real_health_reply_has_the_declared_shape(self):
        # Commands that do not exist on the test machine read as failed checks, not as a broken reply.
        master_api.check(master_api.ref("Saglik"), self.p.health_compute())


class DeviceCheckTests(Fixture):
    """Caddy asks /cihaz-denetle before every panel request (pages, files, API): 204 lets it through. Over
    the socket without Caddy's X-Forwarded-For it is the server itself (root, the installer's probe); through
    Caddy the client must be another Tailscale device. The Host gate stays in front."""

    def setUp(self):
        super().setUp()
        self.serve()
        patch.object(panel, "own_address", side_effect=lambda ip: str(ip) in ("100.66.81.14", "127.0.0.1")).start()
        self.addCleanup(patch.stopall)

    def ask(self, headers, method="GET"):
        if method == "POST":
            headers = dict(headers, **{"Content-Type": "application/json"})
        return test_resources.unix_get(self.sock, "/cihaz-denetle", headers, method=method, body=b"{}" if method == "POST" else None)

    def test_the_socket_itself_passes_without_a_forwarding_header(self):
        status, head, raw = self.ask({})
        self.assertEqual((status, raw, head["Content-Length"]), (204, b"", "0"), "no X-Konsol: a page load carries none")
        self.assertEqual(head["Cache-Control"], "no-store")

    def test_a_remote_tailnet_device_passes(self):
        # Caddy appends the client it saw; the last entry is the one the backend reads.
        for forwarded in ("100.64.0.9", "fd7a:115c:a1e0::9", "::ffff:100.64.0.9", "203.0.113.5, 100.64.0.9"):
            with self.subTest(forwarded=forwarded):
                self.assertEqual(self.ask({"X-Forwarded-For": forwarded})[0], 204)

    def test_any_other_client_is_refused(self):
        for forwarded in ("203.0.113.5", "100.66.81.14", "::ffff:100.66.81.14", "127.0.0.1", "10.8.0.2", "fdcc::2",
                          "100.64.0.9, 203.0.113.5", "yerel", ""):
            with self.subTest(forwarded=forwarded):
                status, _head, raw = self.ask({"X-Forwarded-For": forwarded})
                self.assertEqual((status, json.loads(raw)["error"]),
                                 (403, "Konsol yalnız başka bir Tailscale cihazından kullanılır"))

    def test_an_unknown_host_is_refused(self):
        for host in ("evil.test", "panel.test.evil.test", "panel.ev", "100.64.0.2", "localhost", ""):
            for forwarded in ({}, {"X-Forwarded-For": "100.64.0.9"}):
                with self.subTest(host=host, forwarded=forwarded):
                    status, _head, raw = self.ask(dict(forwarded, Host=host))
                    self.assertEqual((status, json.loads(raw)["error"]), (403, "bu adresten erişilemez"))

    def test_only_get_and_head_answer(self):
        self.assertEqual(self.ask({}, "HEAD")[0], 204)
        self.assertEqual(self.ask({}, "POST")[0], 404)
        self.assertEqual(test_resources.unix_get(self.sock, "/cihaz-denetle/x", {})[0], 404)


class OnlyTheTableAnswers(Fixture):
    """No request reaches the backend outside the route table except the device check Caddy asks. With the
    table emptied, every other path is 404 and no handler runs."""

    def setUp(self):
        super().setUp()
        self.serve()

    def request(self, method, path, body=None):
        headers = {"X-Konsol": "1"}
        if body is not None:
            headers["Content-Type"] = "application/json"
        status, _headers, raw = test_resources.unix_get(self.sock, path, headers, method=method, body=body)
        return status, raw

    def test_nothing_outside_the_table_answers(self):
        paths = sorted({concrete(r) for r in master_api.ROUTES} | {
            "/", "/api", "/api/konsol", "/api/konsol/", "/api/x/y", "/api/state", "/giris.html", "/oturum-denetle",
            "/api/konsol/oturum", "/api/konsol/oturum/giris", "/cihaz-denetle/x", "/api/konsol/erisim/x",
            "/api/konsol/wireguard/nets/wg0"})
        with patch.object(panel.master_api, "match", return_value=(None, None)) as match, \
                patch.object(panel.subprocess, "run", side_effect=AssertionError("no handler may run")):
            for path in paths:
                for method, body in (("GET", None), ("HEAD", None), ("POST", b"{}")):
                    with self.subTest(method=method, path=path):
                        self.assertEqual(self.request(method, path, body)[0], 404)
        self.assertTrue(match.called)

    def test_removed_routes_are_404(self):
        # Generation 3 removed the account and sign-in, the access rows, the applications and Podman, the firewall
        # view, İşlem geçmişi, Gelişmiş and Sistem dosyaları: nothing answers on their paths.
        reads = ("/oturum-denetle", "/api/konsol/oturum", "/api/konsol/erisim", "/api/konsol/islemler", "/api/konsol/gelismis",
                 "/api/konsol/uygulamalar", "/api/konsol/konteynerler", "/api/konsol/guvenlik-duvari", "/api/konsol/ayarlar",
                 "/api/konsol/ayarlar/klasorler", "/api/sistem/liste")
        writes = ("/api/konsol/oturum/giris", "/api/konsol/oturum/cikis", "/api/konsol/hesap/parola", "/api/konsol/uygulama/denetle",
                  "/api/konsol/paylasim/wan")
        with patch.object(panel.subprocess, "run", side_effect=AssertionError("no handler may run")):
            for path in reads:
                self.assertIsNone(master_api.match("GET", path)[0], path)
                for method in ("GET", "HEAD"):
                    with self.subTest(method=method, path=path):
                        self.assertEqual(self.request(method, path)[0], 404)
            for path in writes:
                self.assertIsNone(master_api.match("POST", path)[0], path)
                with self.subTest(path=path):
                    self.assertEqual(self.request("POST", path, b'{"kullanici": "x", "parola": "y"}')[0], 404)
        for name in ("session", "auth", "public_open", "settings", "actions", "containers", "erisim"):
            self.assertFalse(hasattr(panel.Panel, name), name)

    def test_the_device_check_answers_without_the_table(self):
        with patch.object(panel.master_api, "match", side_effect=AssertionError("not through the table")):
            self.assertEqual(self.request("GET", "/cihaz-denetle")[0], 204)

    def test_other_methods_are_not_implemented(self):
        self.assertEqual({name for name in dir(panel.Handler) if name.startswith("do_")}, {"do_GET", "do_HEAD", "do_POST"})
        for method in ("PUT", "DELETE", "PATCH", "OPTIONS"):
            with self.subTest(method=method):
                self.assertEqual(self.request(method, "/api/konsol/kaynaklar")[0], 501)


if __name__ == "__main__":
    unittest.main()
