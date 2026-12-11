"""Per-share DAV authorization over a real, unprivileged loopback socket.

The canonical schema-5 fixture has one policy per share. No existing test fixture or
external service is used.
"""
import base64
from concurrent.futures import ThreadPoolExecutor
import contextlib
import copy
import http.client
import os
from pathlib import Path
import socket
import sys
import tempfile
import threading
import time
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "panel"))
import master_shares as shares
import master_webdav as dav


NOW = 2_000_000_000
PASSWORD = "dav-connection-fixture-password"
CONTENT = b"connection-fixture-content"
READ_METHODS = ("OPTIONS", "GET", "HEAD", "PROPFIND")
WRITE_METHODS = ("PUT", "MKCOL", "DELETE", "MOVE", "COPY")
UNSUPPORTED_METHODS = ("LOCK", "UNLOCK", "PROPPATCH", "POST", "TRACE")


def policy(enabled=True, permission="rw", expires=NOW + 600):
    return {"enabled": enabled, "permission": permission, "expires": expires}


class WebDAVPolicyTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.salt, cls.digest = shares.password_hash(PASSWORD)

    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="dav-connections-")
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.folder = self.root / "alpha"
        self.folder.mkdir()
        (self.folder / "file.txt").write_bytes(CONTENT)
        fd = shares.open_dir(str(self.root), ["alpha"])
        try:
            folder_identity = shares.identity(fd)
        finally:
            os.close(fd)
        self.item = {
            "id": "b" * 24, "path": "alpha", "name": "alpha",
            "username": "fixture-user", "salt": self.salt, "hash": self.digest,
            "identity": folder_identity, "created": NOW - 100, "changed": NOW - 10, **policy(),
        }
        self.config = {"schema": 5, "root": str(self.root), "items": [self.item],
                       "limits": dict(shares.DEFAULT_LIMITS),
                       "blocked": [".cop"]}
        self.enterContext(patch.object(socket, "getfqdn", return_value="localhost"))
        self.clock = self.enterContext(patch.object(dav.time, "time", return_value=NOW))
        self.server = dav.Server(("127.0.0.1", 0), self.config)
        thread = threading.Thread(target=self.server.serve_forever,
                                  kwargs={"poll_interval": 0.01}, daemon=True)
        thread.start()
        self.addCleanup(self.stop_server, self.server, thread)

    def stop_server(self, server, thread):
        server.shutdown()
        server.server_close()
        thread.join(3)
        self.assertFalse(thread.is_alive())
        deadline = time.monotonic() + 3
        while server.connections and time.monotonic() < deadline:
            time.sleep(0.005)
        self.assertFalse(server.connections, "request did not release its connection slot")
        self.assertFalse(any(entry["pending"] for entry in server.limiter.entries.values()))

    def url(self, leaf="file.txt"):
        return f"/s/{self.item['id']}/{leaf}"

    def request(self, method="GET", leaf="file.txt", auth=True, headers=(), body=None):
        fields = {"X-Share-Client-IP": "198.51.100.11", "Connection": "close"}
        if auth is True:
            auth = "Basic " + base64.b64encode(
                f"{self.item['username']}:{PASSWORD}".encode()).decode()
        if auth is not None:
            fields["Authorization"] = auth
        fields.update(headers)
        conn = http.client.HTTPConnection(*self.server.server_address, timeout=4)
        try:
            conn.request(method, self.url(leaf), body=body, headers=fields)
            response = conn.getresponse()
            return response.status, response.read(), dict(response.getheaders())
        finally:
            conn.close()

    def method_request(self, method, **kwargs):
        headers = {"Depth": "0", "Destination": self.url("destination.txt")}
        headers.update(kwargs.pop("headers", {}))
        return self.request(method, headers=headers,
                            body=b"updated" if method == "PUT" else None, **kwargs)

    def assert_no_stage(self):
        self.assertFalse(list(self.root.rglob(".webdav-*")), "staged content leaked")

    def test_canonical_fixture_and_server_budgets_remain_unchanged(self):
        self.assertEqual(set(self.item), shares.ITEM_KEYS)
        self.assertEqual(shares.DEFAULT_LIMITS, {
            "tail_connections": 64, "tail_auth_parallel": 2,
            "auth_failures": 5, "auth_window_seconds": 60, "auth_block_seconds": 300,
            "auth_entries": 4096, "share_failures": 100, "share_window_seconds": 3600,
            "share_block_seconds": 3600,
        })
        self.assertEqual(self.server.limits, shares.DEFAULT_LIMITS)
        self.assertEqual((dav.MAX_UPLOAD, dav.CHUNK, dav.DISK_RESERVE, dav.DISK_RESERVE_DIVISOR),
                         (64 * 1024 ** 3, 1024 ** 2, 5 * 1024 ** 3, 10))
        self.assertEqual((dav.AUTH_CACHE_SECONDS, dav.AUTH_CACHE_SIZE, dav.TAIL_TIMEOUT_SECONDS),
                         (600, 256, 60))

    def test_reads_and_options_advertises_only_the_share_permission(self):
        for permission in ("ro", "rw"):
            self.item["permission"] = permission
            for method in READ_METHODS:
                with self.subTest(permission=permission, method=method):
                    code, body, headers = self.method_request(method)
                    self.assertEqual(code, 207 if method == "PROPFIND" else 200)
                    if method == "GET":
                        self.assertEqual(body, CONTENT)
                    elif method == "HEAD":
                        self.assertEqual(body, b"")
                    elif method == "OPTIONS":
                        allowed = {value.strip() for value in headers["Allow"].split(",")}
                        self.assertEqual(allowed, set(READ_METHODS + (WRITE_METHODS if permission == "rw" else ())))

    def test_ro_blocks_every_write_method(self):
        self.item["permission"] = "ro"
        for method in WRITE_METHODS:
            with self.subTest(method=method):
                self.assertEqual(self.method_request(method)[0], 403)
                self.assertEqual((self.folder / "file.txt").read_bytes(), CONTENT)
                self.assertFalse((self.folder / "destination.txt").exists())
                self.assert_no_stage()

    def test_rw_allows_each_supported_write(self):
        self.assertEqual(self.request("PUT", "new.txt", body=b"created")[0], 201)
        self.assertEqual(self.request("PUT", "new.txt", body=b"replaced")[0], 204)
        self.assertEqual((self.folder / "new.txt").read_bytes(), b"replaced")
        self.assertEqual(self.request("COPY", "new.txt", headers={"Destination": self.url("copy.txt")})[0], 201)
        self.assertEqual((self.folder / "copy.txt").read_bytes(), b"replaced")
        self.assertEqual(self.request("MOVE", "copy.txt", headers={"Destination": self.url("moved.txt")})[0], 201)
        self.assertFalse((self.folder / "copy.txt").exists())
        self.assertEqual((self.folder / "moved.txt").read_bytes(), b"replaced")
        self.assertEqual(self.request("MKCOL", "new-folder")[0], 201)
        for leaf in ("new.txt", "moved.txt", "new-folder"):
            self.assertEqual(self.request("DELETE", leaf)[0], 204)
            self.assertFalse((self.folder / leaf).exists())
        self.assert_no_stage()

    def test_destination_on_another_scheme_or_host_is_refused(self):
        host = "%s:%d" % self.server.server_address
        for destination in ("https://" + host + self.url("copy.txt"),
                            "http://elsewhere.example" + self.url("copy.txt")):
            with self.subTest(destination=destination):
                self.assertEqual(self.request("COPY", headers={"Destination": destination})[0], 403)
        self.assertFalse((self.folder / "copy.txt").exists())
        self.assertEqual(self.request("COPY", headers={"Destination": "http://" + host + self.url("copy.txt")})[0], 201)

    def test_unsupported_methods_remain_405_after_auth_for_ro_and_rw(self):
        for permission in ("ro", "rw"):
            self.item["permission"] = permission
            for method in UNSUPPORTED_METHODS:
                with self.subTest(permission=permission, method=method):
                    self.assertEqual(self.method_request(method)[0], 405)

    def test_disabled_share_denies_all_methods_before_auth_even_with_cached_login(self):
        self.assertEqual(self.request()[0], 200)
        self.item["enabled"] = False
        for method in READ_METHODS + WRITE_METHODS + UNSUPPORTED_METHODS:
            for auth in (True, None):
                with self.subTest(method=method, auth=auth):
                    code, _, headers = self.method_request(method, auth=auth)
                    self.assertEqual(code, 403)
                    self.assertNotIn("WWW-Authenticate", headers)
        self.assertEqual((self.folder / "file.txt").read_bytes(), CONTENT)
        # Switching it back on needs no new password.
        self.item["enabled"] = True
        self.assertEqual(self.request()[:2], (200, CONTENT))

    def test_expiry_is_exact_at_boundary_and_checked_after_authentication(self):
        self.item["expires"] = NOW
        code, _, headers = self.request(auth=None)
        self.assertEqual(code, 401)
        self.assertIn("WWW-Authenticate", headers)
        wrong = "Basic " + base64.b64encode(b"fixture-user:wrong-password").decode()
        self.assertEqual(self.request(auth=wrong)[0], 401)
        for method in READ_METHODS + WRITE_METHODS + UNSUPPORTED_METHODS:
            with self.subTest(method=method):
                self.assertEqual(self.method_request(method)[0], 403)
        self.item["expires"] = NOW + 1
        self.assertEqual(self.request()[0], 200)
        self.item["expires"] = None
        self.clock.return_value = NOW + 10_000
        self.assertEqual(self.request()[0], 200)

    def test_cached_authentication_never_caches_permission_pause_or_expiry(self):
        with patch.object(dav, "password_ok", wraps=dav.password_ok) as verify:
            self.assertEqual(self.request()[0], 200)
            self.assertEqual(verify.call_count, 1)
            self.item["permission"] = "ro"
            self.assertEqual(self.request("PUT", body=b"forbidden")[0], 403)
            self.assertEqual(self.request()[0], 200)
            self.item["enabled"] = False
            self.assertEqual(self.request()[0], 403)
            self.item["enabled"] = True
            self.item["expires"] = NOW
            self.assertEqual(self.request()[0], 403)
            self.item["expires"] = None
            self.assertEqual(self.request()[0], 200)
            self.assertEqual(verify.call_count, 1)

    def test_forwarded_headers_cannot_open_a_disabled_or_readonly_share(self):
        forged = {"X-Share-Scope": "tailscale", "X-Share-Network": "tailscale",
                  "X-Forwarded-For": "100.64.0.9", "X-Forwarded-Host": "paylas.local",
                  "X-Forwarded-Proto": "https", "Forwarded": "for=100.64.0.9;proto=https"}
        self.item["enabled"] = False
        self.assertEqual(self.request(headers=forged)[0], 403)
        self.item.update(enabled=True, permission="ro")
        self.assertEqual(self.request("PUT", headers=forged, body=b"forbidden")[0], 403)
        self.assertEqual(self.request(headers=forged)[0], 200)
        self.assertEqual((self.folder / "file.txt").read_bytes(), CONTENT)

    def test_live_get_chunks_stop_on_expiry_or_disable(self):
        original = dav.Handler.live
        for change in ({"expires": NOW}, {"enabled": False}):
            self.item.update(policy())
            calls = []

            def live(handler):
                if handler.command == "GET" and handler.response_started:
                    calls.append(True)
                    if len(calls) == 2:
                        self.item.update(change)
                return original(handler)

            with self.subTest(change=change), \
                    patch.object(dav, "CHUNK", 4), patch.object(dav.Handler, "live", live):
                with self.assertRaises(http.client.IncompleteRead) as error:
                    self.request()
                self.assertEqual(error.exception.partial, CONTENT[:4])
                self.assertEqual(len(calls), 2)

    def test_live_upload_and_copy_chunks_recheck_policy_and_remove_stage(self):
        original = dav.Handler.staged_file
        for method in ("PUT", "COPY"):
            for change in ({"expires": NOW}, {"enabled": False}, {"permission": "ro"}):
                self.item.update(policy())
                seen = []

                @contextlib.contextmanager
                def staging(handler, parent, chunks, size=0):
                    def changing_chunks():
                        for chunk in chunks:
                            seen.append(True)
                            if len(seen) == 2:
                                self.item.update(change)
                            yield chunk
                    with original(handler, parent, changing_chunks(), size) as temp:
                        yield temp

                with self.subTest(method=method, change=change), \
                        patch.object(dav, "CHUNK", 4), patch.object(dav.Handler, "staged_file", staging):
                    self.assertEqual(self.method_request(method)[0], 403)
                    self.assertEqual(len(seen), 2)
                    self.assertEqual((self.folder / "file.txt").read_bytes(), CONTENT)
                    self.assertFalse((self.folder / "destination.txt").exists())
                    self.assert_no_stage()

    def staged_race(self, method, intervene, overwrite=False):
        """Pause after fsync but before publish; the request still uses real HTTP."""
        entered, release = threading.Event(), threading.Event()
        original = dav.Handler.staged_file
        leaf = "file.txt" if method == "COPY" or overwrite else "new.txt"
        destination = "existing.txt" if overwrite else "new.txt"
        if method == "COPY" and overwrite:
            (self.folder / destination).write_bytes(b"previous-target")

        @contextlib.contextmanager
        def staging(handler, parent, chunks, size=0):
            with original(handler, parent, chunks, size) as temp:
                entered.set()
                if not release.wait(3):
                    raise RuntimeError("staged request was not released")
                yield temp

        with patch.object(dav.Handler, "staged_file", staging), ThreadPoolExecutor(max_workers=1) as pool:
            future = pool.submit(self.request, method, leaf,
                                 headers={"Destination": self.url(destination)},
                                 body=b"staged-content" if method == "PUT" else None)
            try:
                self.assertTrue(entered.wait(3), "request did not finish staging")
                self.assertTrue(list(self.folder.glob(".webdav-*")))
                intervene()
            finally:
                release.set()
            result = future.result(timeout=4)
        self.assert_no_stage()
        self.assertEqual((self.folder / "file.txt").read_bytes(), CONTENT)
        if method == "COPY" and overwrite:
            self.assertEqual((self.folder / destination).read_bytes(), b"previous-target")
        else:
            self.assertFalse((self.folder / "new.txt").exists())
        return result[0]

    def test_staged_put_and_copy_expiry_at_commit_preserves_absent_and_existing_targets(self):
        for method in ("PUT", "COPY"):
            for overwrite in (False, True):
                self.clock.return_value = NOW
                self.item.update(policy(expires=NOW + 10))
                before = copy.deepcopy(self.item)

                def expire():
                    # No registry mutation: a snapshot comparison alone must
                    # not mask a missing final wall-clock expiry check.
                    self.clock.return_value = NOW + 10

                with self.subTest(method=method, overwrite=overwrite):
                    self.assertEqual(self.staged_race(method, expire, overwrite), 403)
                    self.assertEqual(self.item, before)

    def test_staged_put_and_copy_revalidate_disable_and_permission_before_publish(self):
        for method in ("PUT", "COPY"):
            for change in ({"enabled": False}, {"permission": "ro"}):
                self.item.update(policy())
                with self.subTest(method=method, change=change):
                    self.assertEqual(self.staged_race(method, lambda: self.item.update(change)), 403)


if __name__ == "__main__":
    unittest.main()
