"""Schema-5 share policy regressions; temporary files, no host changes.

Run with Python 3.13 unittest. Only schema 5 loads; an older registry fails closed
(no migration, ground rule 1) and is never rewritten.
"""
import copy
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "panel"))
import master_shares as shares


NOW = 2_000_000_000
PASSWORD = "connection-fixture-password"
UNSUPPORTED = "Paylaşım kaydı desteklenmiyor."
SHARED_FIELDS = ("id", "path", "identity", "name", "username", "salt", "hash", "created")
POLICY = ("enabled", "permission", "expires")


def policy(enabled=True, permission="ro", expires=NOW + 604800):
    return {"enabled": enabled, "permission": permission, "expires": expires}


class SharePolicyTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.salt, cls.digest = shares.password_hash(PASSWORD)

    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="share-connections-")
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        for folder in ("srv/alpha", "srv/beta", "run"):
            (self.root / folder).mkdir(parents=True)
        self.env = {
            "SHARE_STATE_FILE": str(self.root / "registry.json"),
            "RUNTIME_DIR": str(self.root / "run"),
            "SERVER_ROOT": str(self.root / "srv"),
            "FILES_PANEL_TRASH": ".cop",
            "SETTINGS_PENDING_FILE": str(self.root / "settings-pending"),
            "SHARE_PORT": "61010", "TAILSCALE_IPV4": "100.64.0.2",
        }
        state = self.root / "state.env"
        state.write_text("".join(f"{key}={value}\n" for key, value in self.env.items()))
        self.manager = shares.Manager(state)
        self.clock = self.enterContext(patch.object(shares.time, "time", return_value=NOW))
        self.restart = self.enterContext(patch.object(self.manager, "restart"))
        # An accidental lifecycle call must never execute a host command.
        self.enterContext(patch.object(shares.subprocess, "run",
                                       side_effect=AssertionError("unexpected host command")))
        fd = shares.open_dir(self.env["SERVER_ROOT"], ["alpha"])
        try:
            folder_identity = shares.identity(fd)
        finally:
            os.close(fd)
        self.item = {
            "id": "a" * 24, "path": "alpha", "identity": folder_identity,
            "name": "alpha", "username": "fixture-user", "salt": self.salt,
            "hash": self.digest, "created": NOW - 200, "changed": NOW - 100, **policy(),
        }
        self.data = {
            "schema": 5, "root": self.env["SERVER_ROOT"],
            "limits": dict(shares.DEFAULT_LIMITS), "items": [self.item],
            "blocked": [".cop"],
        }
        self.write(self.data)

    def write(self, data, path=None):
        shares.atomic(path or self.manager.path, data)

    def disk(self):
        return json.loads(Path(self.manager.path).read_text())

    def save(self, **fields):
        return self.manager.change("save", {"id": self.item["id"], **fields})

    def older(self):
        """A registry as generation 2 wrote it: schema 4, one policy per listener."""
        data = copy.deepcopy(self.data)
        data["schema"] = 4
        item = data["items"][0]
        item["connections"] = {"tailscale": {k: item.pop(k) for k in POLICY}, "wan": policy(False)}
        return data

    def assert_canonical(self, data):
        self.assertEqual(data["schema"], 5)
        for item in data["items"]:
            self.assertEqual(set(item), shares.ITEM_KEYS)
            self.assertIs(type(item["enabled"]), bool)
            self.assertIn(item["permission"], ("ro", "rw"))

    def assert_rejected(self, fields, action="save", message=None):
        before = Path(self.manager.path).read_bytes()
        with self.assertRaises(shares.ShareError) as error:
            self.manager.change(action, {"id": self.item["id"], **fields})
        if message:
            self.assertEqual(str(error.exception), message)
        self.assertEqual(Path(self.manager.path).read_bytes(), before)
        self.assertFalse(Path(self.manager.pending).exists())
        self.restart.assert_not_called()

    def test_older_registry_schemas_fail_closed_without_migration_or_rewrite(self):
        for data in (self.older(), dict(copy.deepcopy(self.data), schema=4)):
            with self.subTest(shape="connections" if "connections" in data["items"][0] else "flat"):
                self.write(data)
                before = Path(self.manager.path).read_bytes()
                mtime = Path(self.manager.path).stat().st_mtime_ns
                for operation in (lambda: shares.load(self.manager.path), self.manager.read,
                                  self.manager.prepare, self.manager.public,
                                  lambda: self.save(enabled=False)):
                    with self.assertRaises(shares.ShareError) as error:
                        operation()
                    self.assertEqual(str(error.exception), UNSUPPORTED)
                self.assertEqual(Path(self.manager.path).read_bytes(), before)
                self.assertEqual(Path(self.manager.path).stat().st_mtime_ns, mtime)
                self.assertFalse(Path(self.manager.pending).exists())
        self.restart.assert_not_called()

    def test_prepare_keeps_a_canonical_registry_untouched(self):
        before = Path(self.manager.path).stat().st_mtime_ns
        with patch.object(shares, "atomic", wraps=shares.atomic) as atomic:
            self.manager.prepare()
            atomic.assert_not_called()
        self.assertEqual(Path(self.manager.path).stat().st_mtime_ns, before)
        self.assert_canonical(self.disk())
        self.assertEqual(Path(self.manager.path).stat().st_mode & 0o777, 0o600)
        self.assertTrue(shares.password_ok(self.disk()["items"][0], PASSWORD))
        self.restart.assert_not_called()

    def test_prepare_creates_empty_schema5_registry(self):
        Path(self.manager.path).unlink()
        self.manager.prepare()
        self.assert_canonical(self.disk())
        self.assertEqual(self.disk()["items"], [])

    def test_invalid_schema_or_policy_shape_fails_closed_without_rewriting(self):
        variants = []
        for schema in (None, 2, 3, 4, 6, "5", True):
            variants.append(dict(copy.deepcopy(self.data), schema=schema))
        for field, value in (("enabled", 1), ("enabled", "true"), ("permission", "write"),
                             ("permission", None), ("expires", True), ("expires", "tomorrow"),
                             ("expires", 0), ("expires", float("nan")), ("expires", float("inf"))):
            data = copy.deepcopy(self.data)
            data["items"][0][field] = value
            variants.append(data)
        for field in POLICY:
            data = copy.deepcopy(self.data)
            del data["items"][0][field]
            variants.append(data)
        # A key this version does not write, at the top or in an item, fails closed too (DD-271).
        for place, key in (("top", "enabled"), ("item", "connections"), ("item", "tail_enabled")):
            data = copy.deepcopy(self.data)
            (data if place == "top" else data["items"][0])[key] = True
            variants.append(data)
        for items in (None, {}, [None]):
            variants.append(dict(copy.deepcopy(self.data), items=items))
        for index, data in enumerate(variants):
            with self.subTest(case=index):
                self.write(data)
                before = Path(self.manager.path).read_bytes()
                for operation in (self.manager.read, self.manager.prepare, self.manager.public,
                                  lambda: self.save(enabled=False)):
                    with self.assertRaises(shares.ShareError):
                        operation()
                self.assertEqual(Path(self.manager.path).read_bytes(), before)
                self.assertFalse(Path(self.manager.pending).exists())

    def test_fields_this_version_does_not_accept_are_invalid(self):
        for field, value in (("connections", {"tailscale": {"enabled": False}}), ("ack_wan_http", True),
                             ("networks", ["tailscale"]), ("paused", True), ("expires", None),
                             ("unknown", True)):
            for mixed in (False, True):
                with self.subTest(field=field, mixed=mixed):
                    request = {field: value}
                    if mixed:
                        request["enabled"] = False
                    self.assert_rejected(request, message="Geçersiz paylaşım alanı.")
        # The pause request itself is gone (DD-267); an unknown action changes nothing.
        self.assert_rejected({}, action="pause", message="Geçersiz paylaşım işlemi.")

    def test_new_share_defaults_to_enabled_ro_seven_days(self):
        self.manager.change("save", {"path": "beta", "username": "new-reader", "password": PASSWORD})
        created = next(i for i in self.disk()["items"] if i["path"] == "beta")
        self.assert_canonical(self.disk())
        self.assertEqual({k: created[k] for k in POLICY}, policy())
        self.assertEqual((created["created"], created["changed"]), (NOW, NOW))
        self.assertTrue(shares.password_ok(created, PASSWORD))

    def test_partial_save_preserves_credentials_and_absolute_expiry(self):
        self.item.update(policy(True, "rw", NOW + 111))
        self.write(self.data)
        original = copy.deepcopy(self.item)
        self.clock.return_value = NOW + 40
        self.save(enabled=False)
        expected = dict(original, enabled=False, changed=NOW + 40)
        self.assertEqual(self.disk()["items"][0], expected)
        self.save(enabled=True)
        actual = self.disk()["items"][0]
        self.assertEqual({k: actual[k] for k in POLICY}, {k: original[k] for k in POLICY})
        for key in SHARED_FIELDS:
            self.assertEqual(actual[key], original[key])

    def test_days_changes_only_the_expiry(self):
        for days in (0, 1, 7, 30):
            with self.subTest(days=days):
                self.write(self.data)
                self.save(days=days)
                actual = self.disk()["items"][0]
                expected = dict(policy(), expires=NOW + days * 86400 if days else None)
                self.assertEqual({k: actual[k] for k in POLICY}, expected)

    def test_toggle_does_not_renew_expired_share_or_rebind_replaced_folder(self):
        self.item.update(policy(False, "rw", NOW - 1))
        self.write(self.data)
        (self.root / "srv/alpha").rename(self.root / "srv/original")
        (self.root / "srv/alpha").mkdir()
        self.save(enabled=True)
        actual = self.disk()["items"][0]
        self.assertEqual(actual["identity"], self.item["identity"])
        self.assertEqual({k: actual[k] for k in POLICY}, policy(True, "rw", NOW - 1))
        row = self.manager.public()["items"][0]
        self.assertFalse(row["available"])
        self.assertFalse(row["active"])

    def test_off_retains_account_and_can_resume_without_new_password(self):
        self.save(enabled=False)
        actual = self.disk()["items"][0]
        for key in SHARED_FIELDS:
            self.assertEqual(actual[key], self.item[key])
        self.assertTrue(shares.password_ok(actual, PASSWORD))
        row = self.manager.public()["items"][0]
        self.assertFalse(row["active"])
        self.assertEqual(row["reason"], "Paylaşım kapalı.")
        self.save(enabled=True)
        self.assertEqual({k: self.disk()["items"][0][k] for k in POLICY}, {k: self.item[k] for k in POLICY})

    def test_policy_types_and_values_are_strict(self):
        for field, values in {
            "enabled": (None, 0, 1, "true"),
            "permission": (None, "RW", "write", False),
            "days": (None, True, "7", 7.0, -1, 2),
        }.items():
            for value in values:
                with self.subTest(field=field, value=value):
                    self.assert_rejected({field: value})

    def test_explicit_rw_requires_true_ack_in_the_same_request(self):
        for ack in (None, False, 1, "true"):
            with self.subTest(ack=ack):
                self.assert_rejected({"permission": "rw", "ack_write": ack})
        self.save(permission="rw", ack_write=True)
        self.assertEqual(self.disk()["items"][0]["permission"], "rw")
        self.restart.reset_mock()
        # Already RW: naming it again still needs the acknowledgement.
        self.assert_rejected({"permission": "rw"})

    def test_public_view_has_the_policy_and_its_state_without_secrets(self):
        self.item.update(policy(True, "rw", NOW))
        self.write(self.data)
        before = Path(self.manager.path).read_bytes()
        public = self.manager.public()
        self.assertEqual(set(public), {"host", "items", "max", "limits"})
        self.assertEqual(public["host"], "http://100.64.0.2:61010")
        self.assertEqual(public["limits"], shares.DEFAULT_LIMITS)
        row = public["items"][0]
        self.assertEqual(set(row), {"id", "path", "name", "username", "created", "changed", "type", "available",
                                    "enabled", "permission", "expires", "expired", "active", "reason", "url"})
        for key in POLICY:
            self.assertEqual(row[key], self.item[key])
        for key in ("available", "expired", "active"):
            self.assertIs(type(row[key]), bool)
        self.assertTrue(row["expired"])
        self.assertFalse(row["active"])
        self.assertTrue(row["reason"])
        self.assertEqual(row["url"], f"http://100.64.0.2:61010/s/{self.item['id']}/")
        self.assertNotIn(self.digest, json.dumps(public))
        self.assertNotIn(self.salt, json.dumps(public))
        self.assertEqual(Path(self.manager.path).read_bytes(), before)
        self.item["expires"] = None
        self.write(self.data)
        row = self.manager.public()["items"][0]
        self.assertEqual((row["expired"], row["active"], row["reason"]), (False, True, ""))

    def test_public_missing_folder_is_inactive_with_a_reason(self):
        (self.root / "srv/alpha").rename(self.root / "srv/moved")
        row = self.manager.public()["items"][0]
        self.assertFalse(row["available"])
        self.assertFalse(row["active"])
        self.assertEqual(row["reason"], "Klasör bulunamadı veya değiştirildi.")

    def test_pending_recovery_restores_registry_before_restart_and_keeps_pending_on_failure(self):
        previous = copy.deepcopy(self.data)
        previous["items"][0].update(policy(False, "rw", NOW - 10))
        for operation in (self.manager.prepare, self.manager.guard):
            with self.subTest(operation=operation.__name__):
                self.write(self.data)
                self.write(previous, self.manager.pending)
                self.restart.reset_mock()

                def restarting():
                    self.assertEqual(self.disk(), previous)
                    self.assertTrue(Path(self.manager.pending).exists())
                    raise shares.ShareError("fixture restart failure")

                self.restart.side_effect = restarting
                with self.assertRaises(shares.ShareError):
                    operation()
                self.assertTrue(Path(self.manager.pending).exists())
                self.restart.side_effect = None
                operation()
                self.assertFalse(Path(self.manager.pending).exists())
                self.assert_canonical(self.disk())
                self.assertEqual(self.disk(), previous)
                restored = self.disk()["items"][0]
                for key in SHARED_FIELDS:
                    self.assertEqual(restored[key], self.item[key])

    def test_guard_without_a_snapshot_changes_nothing(self):
        before = Path(self.manager.path).read_bytes()
        self.manager.guard()
        self.assertEqual(Path(self.manager.path).read_bytes(), before)
        self.restart.assert_not_called()

    def test_older_pending_schema_is_never_recovered_into_the_registry(self):
        for pending in (self.older(), dict(copy.deepcopy(self.data), schema=4)):
            with self.subTest(shape="connections" if "connections" in pending["items"][0] else "flat"):
                self.write(self.data)
                self.write(pending, self.manager.pending)
                before = Path(self.manager.path).read_bytes()
                pending_before = Path(self.manager.pending).read_bytes()
                for operation in (self.manager.prepare, self.manager.guard):
                    with self.assertRaises(shares.ShareError) as error:
                        operation()
                    self.assertEqual(str(error.exception), UNSUPPORTED)
                    self.assertEqual(Path(self.manager.path).read_bytes(), before)
                    self.assertEqual(Path(self.manager.pending).read_bytes(), pending_before)
                # Without a registry, the old pending file does not become a new one either.
                Path(self.manager.path).unlink()
                with self.assertRaises(shares.ShareError):
                    self.manager.prepare()
                self.assertFalse(Path(self.manager.path).exists())
                self.assertEqual(Path(self.manager.pending).read_bytes(), pending_before)
                Path(self.manager.pending).unlink()
        self.restart.assert_not_called()

    def test_load_does_not_import_custom_runtime_limits(self):
        data = copy.deepcopy(self.data)
        data["limits"] = {"tail_connections": 10000, "tail_auth_parallel": 10000}
        self.write(data)
        self.assertEqual(shares.load(self.manager.path)["limits"], shares.DEFAULT_LIMITS)

    def test_failed_restart_rolls_back_policy_and_credentials(self):
        before = Path(self.manager.path).read_bytes()
        self.restart.side_effect = [shares.ShareError("fixture restart failure"), None]
        with self.assertRaises(shares.ShareError) as error:
            self.save(enabled=False, permission="rw", ack_write=True, password="another-password")
        self.assertIn("önceki kayıt geri yüklendi", str(error.exception))
        self.assertEqual(Path(self.manager.path).read_bytes(), before)
        self.assertEqual(self.restart.call_count, 2)
        self.assertFalse(Path(self.manager.pending).exists())


if __name__ == "__main__":
    unittest.main()
