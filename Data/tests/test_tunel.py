"""DD-299: master_tunel, Konsol's client for the tunnel hub's management socket. A real Unix-socket HTTP
server stands in for the hub: replies pass through, a hub refusal keeps its status and message, a 204 is
{}, any other failure is 502 and a missing hub 503."""
import http.server
import json
from pathlib import Path
import socketserver
import sys
import tempfile
import threading
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "panel"))
import master_tunel  # noqa: E402


class Hub(http.server.BaseHTTPRequestHandler):
    seen = []

    def log_message(self, *_args):
        pass

    def reply(self, code, body=None):
        raw = b"" if body is None else json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        Hub.seen.append(("GET", self.path, None))
        if self.path == "/api/v1/status":
            self.reply(200, {"agents_registered": 2, "agents_online": 1})
        else:
            self.reply(500, {"error": "iç hata"})

    def do_DELETE(self):
        Hub.seen.append(("DELETE", self.path, None))
        self.reply(204) if self.path == "/api/v1/agents/a%2Fb" else self.reply(404, {"error": "ajan bulunamadı"})

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        Hub.seen.append(("POST", self.path, body))
        if body.get("name") == "var":
            self.reply(409, {"error": "bu adda bir ajan zaten var"})
        else:
            self.reply(201, dict(body, token="GIZLI", hub_url="wss://203.0.113.7:443", fingerprint="sha256:ab",
                                 install={"code": "c", "expires_at": "t", "linux": "l", "windows": "w"}))


class Server(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    daemon_threads = True

    def get_request(self):
        sock, _ = super().get_request()
        return sock, ("tunel", 0)


class ClientTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="tx")
        self.addCleanup(temp.cleanup)
        self.env = {"TUNEL_SOCKET": str(Path(temp.name) / "y.sock")}
        Hub.seen = []

    def serve(self):
        server = Server(self.env["TUNEL_SOCKET"], Hub)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)

    def test_missing_hub_is_503(self):
        with self.assertRaises(master_tunel.TunelError) as caught:
            master_tunel.call(self.env, "GET", "/status")
        self.assertEqual(caught.exception.status, 503)

    def test_replies_refusals_and_failures(self):
        self.serve()
        self.assertEqual(master_tunel.call(self.env, "GET", "/status")["agents_online"], 1)
        new = master_tunel.add_agent(self.env, {"name": "yeni"})
        self.assertNotIn("token", new)
        self.assertEqual(new["install"]["code"], "c")
        self.assertEqual(Hub.seen[-1], ("POST", "/api/v1/agents", {"name": "yeni"}))
        with self.assertRaises(master_tunel.TunelError) as caught:
            master_tunel.add_agent(self.env, {"name": "var"})
        self.assertEqual((caught.exception.status, str(caught.exception)), (409, "bu adda bir ajan zaten var"))
        self.assertEqual(master_tunel.remove_agent(self.env, "a/b"), {"ok": True})
        with self.assertRaises(master_tunel.TunelError) as caught:
            master_tunel.remove_rule(self.env, "r00000000")
        self.assertEqual(caught.exception.status, 404)
        with self.assertRaises(master_tunel.TunelError) as caught:
            master_tunel.call(self.env, "GET", "/agents")
        self.assertEqual((caught.exception.status, str(caught.exception)), (502, "iç hata"))


if __name__ == "__main__":
    unittest.main()
