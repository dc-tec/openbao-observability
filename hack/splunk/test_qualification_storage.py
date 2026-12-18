"""Exercise the hosted storage setup without privileges, Docker or Splunk."""

import io
import os
import stat
import tempfile
import unittest
from contextlib import ExitStack, redirect_stdout
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import Mock, call, patch

import qualification_storage as storage


class StorageTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.volume = self.root / "var"
        self.volume.mkdir(mode=0o700)
        stack = ExitStack()
        self.addCleanup(stack.close)
        self.output = stack.enter_context(redirect_stdout(io.StringIO()))
        self.owner = stack.enter_context(patch.object(os, "fchown"))
        self.ids = Mock()
        for name in ("setgroups", "setgid", "setuid"):
            stack.enter_context(patch.object(os, name, getattr(self.ids, name)))
        stack.enter_context(patch.object(os, "geteuid", return_value=792))
        stack.enter_context(patch.object(os, "getegid", return_value=793))

    def test_fresh_volume(self):
        account = SimpleNamespace(pw_uid=792, pw_gid=793)
        with ExitStack() as stack:
            stack.enter_context(patch.object(storage, "VOLUME", self.volume))
            stack.enter_context(
                patch.object(Path, "read_bytes", return_value=b"1 0 0:1 / " + os.fsencode(self.volume) + b" rw")
            )
            stack.enter_context(patch.object(storage.pwd, "getpwnam", return_value=account))
            stack.enter_context(patch.object(storage.grp, "getgrnam", return_value=SimpleNamespace(gr_gid=793)))
            stack.enter_context(patch.dict(os.environ, SPLUNK_USER="splunk", SPLUNK_GROUP="splunk"))
            storage.prepare()
        self.owner.assert_called_once()
        self.assertEqual(self.owner.call_args.args[1:], (792, 793))
        self.assertEqual(stat.S_IMODE(self.volume.stat().st_mode), 0o750)
        self.assertEqual(self.ids.mock_calls, [call.setgroups([]), call.setgid(793), call.setuid(792)])
        for name in ("log", "run"):
            self.assertEqual(list((self.volume / name / "splunk").iterdir()), [])
        self.assertIn("storage access=passed uid=792 gid=793", self.output.getvalue())

    def test_refuse_populated_or_linked_volume(self):
        sentinel = self.volume / ".existing"
        sentinel.write_text("unchanged")
        alias = self.root / "linked"
        alias.symlink_to(self.volume)
        for path in (self.volume, alias):
            with self.assertRaises(ValueError):
                storage.initialize(path, 792, 793)
        self.owner.assert_not_called()
        self.assertEqual(sentinel.read_text(), "unchanged")
        self.assertEqual(stat.S_IMODE(self.volume.stat().st_mode), 0o700)
        self.assertNotIn(".existing", self.output.getvalue())

    def test_refuse_empty_symlink_and_root_identity(self):
        link = self.root / "alias"
        link.symlink_to(self.volume)
        for path, uid, gid in ((link, 792, 793), (self.volume, 0, 793), (self.volume, 792, 0)):
            with self.assertRaises(ValueError):
                storage.initialize(path, uid, gid)
        self.owner.assert_not_called()

    def test_missing_mount(self):
        with patch.object(Path, "read_bytes", return_value=b"1 0 0:1 / / rw - overlay overlay rw"):
            with self.assertRaisesRegex(ValueError, "separate data mount"):
                storage.prepare()
        self.owner.assert_not_called()

    def test_wrong_service_identity(self):
        with self.assertRaisesRegex(ValueError, "wrong service identity"):
            storage.check_access(self.volume, 999, 793)
        self.assertEqual(list(self.volume.iterdir()), [])

    def test_refuse_link_created_before_access(self):
        outside = self.root / "elsewhere"
        outside.mkdir()
        (self.volume / "log").symlink_to(outside)
        with self.assertRaises(FileExistsError):
            storage.check_access(self.volume, 792, 793)
        self.assertEqual(list(outside.iterdir()), [])

    def test_write_failure_stops_initialization(self):
        with patch.object(Path, "open", side_effect=PermissionError):
            with self.assertRaises(PermissionError):
                storage.check_access(self.volume, 792, 793)
        self.assertNotIn("access=passed", self.output.getvalue())
        self.assertFalse((self.volume / "run").exists())
