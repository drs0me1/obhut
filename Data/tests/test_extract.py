"""DD-296: "Buraya çıkar" in the Files backend. The archive tools are fakes (lsar's listing, unar writing into
the staging folder), so what is tested is this backend's own part: the refusals before anything is written, the
staging folder that never survives, links and special files dropped, the free name, one job at a time."""
import json
import os
from pathlib import Path
import resource
import sys
import tempfile
import time
import types
import unittest
from unittest.mock import patch

from test_files_upload import fp

GIB = 1024 ** 3


def listing(*sizes, encrypted=False):
    return json.dumps({"lsarContents": [{"XADFileName": "f%d" % i, "XADFileSize": size, **({"XADIsEncrypted": 1} if encrypted else {})}
                                        for i, size in enumerate(sizes)]}).encode()


class ExtractTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name).resolve()
        (self.root / "indirilen").mkdir()
        (self.root / "indirilen/Film.rar").write_bytes(b"Rar!")
        self.files = fp.Files(str(self.root), ".cop")
        self.listed = (0, listing(10, 20), b"")
        self.unpack = lambda staging: (staging / "Film").mkdir() or (staging / "Film/film.mkv").write_bytes(b"x")
        self.rc, self.calls = 0, []
        patch.object(fp, "archive_tool", side_effect=self.tool).start()
        self.addCleanup(patch.stopall)

    def tool(self, dir_fd, argv, seconds, file_limit=None):
        self.calls.append((argv, file_limit))
        if argv[0] == "lsar":
            return self.listed
        staging = self.root / "indirilen" / argv[3][2:]
        self.assertTrue(staging.is_dir())
        self.unpack(staging)
        return self.rc, b"", b"This archive requires a password to unpack." if self.rc == 2 else b""

    def staging_left(self):
        return [p.name for p in (self.root / "indirilen").iterdir() if p.name.startswith(fp.EXTRACT_STAGING)]

    def refused(self, parts, code):
        with self.assertRaises(fp.PanelError) as err:
            self.files.extract_plan(parts)
        self.assertEqual(err.exception.code, code, err.exception.message)
        self.assertEqual(self.staging_left(), [])
        return err.exception.message

    def test_plan_refuses_before_anything_is_written(self):
        self.assertEqual(self.files.extract_plan(["indirilen", "Film.rar"]), (["indirilen"], "Film.rar", 30))
        self.assertEqual(self.calls[-1][0], ["lsar", "-j", "./Film.rar"])
        (self.root / "indirilen/a.zip").write_bytes(b"PK")
        self.assertIn(".rar", self.refused(["indirilen", "a.zip"], 400))
        (self.root / "indirilen/Dizi.part02.rar").write_bytes(b"Rar!")
        self.assertIn("ilk parça", self.refused(["indirilen", "Dizi.part02.rar"], 400))
        (self.root / "indirilen/Dizi.part01.rar").write_bytes(b"Rar!")
        self.files.extract_plan(["indirilen", "Dizi.part01.rar"])
        (self.root / "indirilen/klasor.rar").mkdir()
        self.refused(["indirilen", "klasor.rar"], 400)
        os.symlink("Film.rar", self.root / "indirilen/bag.rar")
        self.refused(["indirilen", "bag.rar"], 400)
        self.listed = (0, listing(10, encrypted=True), b"")
        self.assertIn("parola", self.refused(["indirilen", "Film.rar"], 422))
        self.listed = (2, b"", b"This archive requires a password to unpack. Use the -p option to provide one.")
        self.assertIn("parola", self.refused(["indirilen", "Film.rar"], 422))
        self.listed = (1, b"", b"Couldn't open archive.")
        self.assertIn("okunamadı", self.refused(["indirilen", "Film.rar"], 422))
        self.listed = (0, b"not json", b"")
        self.refused(["indirilen", "Film.rar"], 422)
        self.listed = (0, listing(*([1] * (fp.EXTRACT_MAX_ENTRIES + 1))), b"")
        self.refused(["indirilen", "Film.rar"], 422)
        self.listed = (0, listing(10 ** 18), b"")
        self.refused(["indirilen", "Film.rar"], 507)
        self.refused([], 400)

    def test_extract_places_the_one_item_under_a_free_name_and_removes_the_staging_folder(self):
        self.assertEqual(self.files.extract(["indirilen"], "Film.rar"), "Film")
        self.assertEqual((self.root / "indirilen/Film/film.mkv").read_bytes(), b"x")
        argv, limit = self.calls[-1]
        self.assertEqual((argv[:3], argv[4]), (["unar", "-q", "-o"], "./Film.rar"))
        self.assertGreaterEqual(limit, 0, "no file may grow past the room the disk has")
        self.assertEqual(self.files.extract(["indirilen"], "Film.rar"), "Film (2)")
        self.assertEqual(self.staging_left(), [])

    def test_links_and_special_files_never_leave_the_staging_folder(self):
        def unpack(staging):
            (staging / "Film/alt").mkdir(parents=True)
            (staging / "Film/alt/a.txt").write_text("a")
            os.symlink("/etc/passwd", staging / "Film/parola")
            os.symlink("/etc", staging / "Film/alt/klasor")
            os.mkfifo(staging / "Film/boru")
            os.chmod(staging / "Film/alt/a.txt", 0o400)
            os.chmod(staging / "Film/alt", 0o500)
        self.unpack = unpack
        self.assertEqual(self.files.extract(["indirilen"], "Film.rar"), "Film")
        found = sorted(str(p.relative_to(self.root / "indirilen/Film")) for p in (self.root / "indirilen/Film").rglob("*"))
        self.assertEqual(found, ["alt", "alt/a.txt"])
        self.assertEqual([oct((self.root / "indirilen/Film" / p).stat().st_mode & 0o777) for p in found], ["0o775", "0o664"])

    def test_a_failed_or_empty_extraction_leaves_nothing_behind(self):
        for rc, unpack, text in ((2, self.unpack, "parola"), (1, self.unpack, "çıkarılamadı"), (-9, self.unpack, "bellek"),
                                 (0, lambda staging: None, "kalmadı"),
                                 (0, lambda staging: os.symlink("/etc", staging / "Film"), "kalmadı")):
            self.rc, self.unpack = rc, unpack
            with self.subTest(text=text), self.assertRaises(fp.PanelError) as err:
                self.files.extract(["indirilen"], "Film.rar")
            self.assertIn(text, err.exception.message)
            self.assertEqual(sorted(p.name for p in (self.root / "indirilen").iterdir()), ["Film.rar"])

    def test_one_job_at_a_time_and_its_result_is_the_job_state(self):
        panel = fp.Panel(types.SimpleNamespace(root=str(self.root), trash=".cop", domain="", version="test"))
        audits = []
        hold = {"wait": True}
        real = self.unpack
        def slow(staging):
            while hold["wait"]:
                time.sleep(.01)
            real(staging)
        self.unpack = slow
        started = panel.extract_start(["indirilen", "Film.rar"], lambda detail, ok: audits.append((detail, ok)))
        self.assertEqual((started["durum"], started["arsiv"], started["klasor"]), ("calisiyor", "Film.rar", "indirilen"))
        with self.assertRaises(fp.PanelError) as err:
            panel.extract_start(["indirilen", "Film.rar"], lambda *a: None)
        self.assertEqual(err.exception.code, 409)
        hold["wait"] = False
        for _ in range(200):
            if panel.extract_job["durum"] != "calisiyor":
                break
            time.sleep(.01)
        self.assertEqual((panel.extract_job["durum"], panel.extract_job["sonuc"]), ("tamam", "Film"))
        self.assertEqual(audits, [("indirilen/Film.rar -> Film", True)])
        # A refusal starts no job and keeps the last result.
        with self.assertRaises(FileNotFoundError):
            panel.extract_start(["indirilen", "yok.rar"], lambda *a: None)
        self.assertEqual(panel.extract_job["durum"], "tamam")


@unittest.skipUnless(os.path.isdir("/proc/self/fd") and hasattr(resource, "prlimit"), "Linux /proc and prlimit")
class ArchiveToolTests(unittest.TestCase):
    """The real archive_tool with Python standing in for lsar/unar: the folder it runs in, the size limit,
    the timeout and a missing tool."""
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.fd = os.open(self.tmp.name, os.O_RDONLY | os.O_DIRECTORY)
        self.addCleanup(os.close, self.fd)

    def tool(self, code, seconds=30, file_limit=None):
        return fp.archive_tool(self.fd, [sys.executable, "-c", code], seconds, file_limit)

    def test_it_runs_in_the_given_folder(self):
        rc, out, _err = self.tool("import os; open('yeni', 'w').write('x'); print(os.getcwd())")
        self.assertEqual((rc, (Path(self.tmp.name) / "yeni").read_text()), (0, "x"))
        self.assertEqual(os.path.realpath(out.decode().strip()), os.path.realpath(self.tmp.name))

    def test_no_file_grows_past_the_limit(self):
        code = "import time, signal; signal.signal(signal.SIGXFSZ, signal.SIG_IGN); time.sleep(0.5); " \
               "f = open('buyuk', 'wb'); f.write(b'x' * 8192); f.close()"
        rc, _out, err = self.tool(code, file_limit=4096)
        self.assertNotEqual(rc, 0, err)
        self.assertLessEqual((Path(self.tmp.name) / "buyuk").stat().st_size, 4096)

    def test_a_tool_past_its_time_is_killed(self):
        with patch.object(fp, "EXTRACT_POLL_SECONDS", 0.2), self.assertRaises(fp.PanelError) as err:
            self.tool("import time; time.sleep(30)", seconds=0.5)
        self.assertEqual(err.exception.code, 504)

    def test_a_missing_tool_says_so(self):
        with self.assertRaises(fp.PanelError) as err:
            fp.archive_tool(self.fd, ["/yok/unar"], 5)
        self.assertEqual(err.exception.code, 503)


if __name__ == "__main__":
    unittest.main()
