"""Stage 3 actionable share conflicts retain fail-closed configuration reads."""
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "panel"))
import master_shares as s


class Stage3SharePathTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="share-paths-")
        self.addCleanup(temp.cleanup)
        root = Path(temp.name).resolve()
        for name in ("srv/alpha", "run"):
            (root / name).mkdir(parents=True)
        env = dict(SHARE_STATE_FILE=str(root / "registry"), RUNTIME_DIR=str(root / "run"),
                   SERVER_ROOT=str(root / "srv"), FILES_PANEL_TRASH=".cop",
                   SETTINGS_PENDING_FILE=str(root / "settings-pending"),
                   SHARE_PORT="61010", TAILSCALE_IPV4="100.64.0.2")
        state = root / "state.env"
        state.write_text("".join(k + "=" + v + "\n" for k, v in env.items()))
        self.m = s.Manager(state)
        with patch.object(self.m, "restart"):
            self.m.change("save", dict(path="alpha", username="reader", password="Test12345"))
        self.item = self.m.read()["items"][0]

    def test_internal_conflict_names_the_reserved_path_and_leaves_registry_untouched(self):
        before = Path(self.m.path).read_bytes()
        data = self.m.read()
        # The trash is the base's own reserved name; as a hidden folder it never reaches a share.
        self.assertEqual(data["blocked"], [".cop"])
        for path in (".cop", ".cop/old"):
            with self.subTest(path=path), self.assertRaisesRegex(s.ShareError, "gizli/iç klasörler"):
                self.m.validate_path(data, path)
        # A reserved entry is named in the refusal, whether the share would contain it or sit inside it.
        data["blocked"].append("media/pending")
        for path in ("media", "media/pending", "media/pending/part"):
            with self.subTest(path=path), self.assertRaisesRegex(s.ShareError, "iç/geçici alan “media/pending”"):
                self.m.validate_path(data, path)
        self.assertEqual(Path(self.m.path).read_bytes(), before)

    def test_existing_share_conflict_names_its_path_and_exclusion_still_works(self):
        before = Path(self.m.path).read_bytes()
        with self.assertRaisesRegex(s.ShareError, "mevcut paylaşım “alpha”"):
            self.m.validate_path(self.m.read(), "alpha/child")
        path, identity = self.m.validate_path(self.m.read(), "alpha", self.item["id"])
        self.assertEqual((path, identity), ("alpha", self.item["identity"]))
        self.assertEqual(Path(self.m.path).read_bytes(), before)


if __name__ == "__main__":
    unittest.main()
