import hashlib
import io
import os
from pathlib import Path
import tarfile
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

from deploy import receive


def package(*names):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w") as archive:
        for name in names:
            item = tarfile.TarInfo(name)
            item.size = 4
            archive.addfile(item, io.BytesIO(b"test"))
    return buf.getvalue()


class DeployTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        base = Path(tmp.name).resolve()
        (base / "releases").mkdir()
        self.previous = base / "old"
        self.previous.mkdir()
        self.current = base / "current"
        self.current.symlink_to(self.previous)
        self.start(patch.multiple(receive, BASE=base, CURRENT=self.current))
        self.backup = self.start(patch.object(receive.subprocess, "run"))
        self.restart = self.start(patch.object(receive, "restart_and_check"))

    def start(self, patcher):
        self.addCleanup(patcher.stop)
        return patcher.start()

    def send(self, data, digest=None):
        command = "deploy " + "b" * 40 + " " + (digest or hashlib.sha256(data).hexdigest())
        with patch.dict(os.environ, SSH_ORIGINAL_COMMAND=command), patch.object(
            receive.sys, "stdin", SimpleNamespace(buffer=io.BytesIO(data))
        ):
            receive.deploy()

    def test_release(self):
        self.send(package("takt", "web/dist/index.html"))
        self.assertNotEqual(self.current.resolve(), self.previous)
        self.backup.assert_called_once()
        self.restart.assert_called_once_with(self.current.resolve())

    def test_rollback(self):
        self.restart.side_effect = [RuntimeError("test"), None]
        with self.assertRaisesRegex(RuntimeError, "test"):
            self.send(package("takt", "web/dist/index.html"))
        self.assertEqual(self.current.resolve(), self.previous)
        self.assertEqual(self.restart.call_count, 2)
        self.restart.assert_called_with(self.previous)

    def test_bad_release(self):
        with self.assertRaises(ValueError):
            self.send(package("web/dist/../../escape"))
        with self.assertRaises(SystemExit):
            self.send(package("takt", "web/dist/index.html"), "0" * 64)
        self.backup.assert_not_called()
        self.restart.assert_not_called()
        self.assertEqual(self.current.resolve(), self.previous)
