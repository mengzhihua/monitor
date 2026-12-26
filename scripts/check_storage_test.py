"""Exercise the actual index so a staged artifact cannot hide behind a clean working copy."""
import importlib.util
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("storage", Path(__file__).with_name("check-storage.py"))
storage = importlib.util.module_from_spec(spec)
spec.loader.exec_module(storage)


class StorageTests(unittest.TestCase):
    # A git hook or a linked worktree can export its own index. Keep git add
    # confined to the fixture even when the parent has set GIT_DIR etc.
    @patch.dict(os.environ, {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}, clear=True)
    def test_forced_artifacts_and_duplicate_bytes(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            subprocess.run(["git", "init", "-q"], cwd=root, check=True)
            (root / ".gitignore").write_text("*.zip\n")
            (root / "bundle.zip").write_bytes(b"test")
            files = ["space 1", "数据"]
            for name in files:
                (root / name).write_bytes(b"x" * storage.DUPLICATE)
            subprocess.run(["git", "add", "-f", "."], cwd=root, check=True)
            (root / files[0]).write_bytes(b"changed")
            (root / "bundle.zip").unlink()
            (root / "unstaged").write_bytes(b"x" * (storage.MAX_FILE + 1))
            errors = list(storage.check(storage.index(root)))
            self.assertEqual(len(errors), 2, errors)
            self.assertIn("duplicate", str(errors))
            self.assertIn("bundle.zip", str(errors))

    def test_boundaries(self):
        for path in ["core/bin/monitord", "web/node_modules/x", "app/build/local", "reports/trace",
                     "main.o", "core/sensor.so", "local/tier0/100.blk", "db/wal.v1.tmp", ".cache/data",
                     "core/internal/api/ui/dist/.gitkeep", "dir/.monitor-versions/a", "User.APK"]:
            self.assertTrue(storage.generated(path, 1), path)
        self.assertFalse(storage.generated("core/internal/api/ui/dist/.gitkeep", 0))
        self.assertFalse(storage.generated("web/src/builders/tool.ts", 5))
        for path, limit in [("asset.bin", storage.MAX_FILE), *storage.LIMITS.items()]:
            self.assertEqual(list(storage.check([(path, b"1", limit)])), [])
            self.assertTrue(list(storage.check([(path, b"1", limit + 1)])))


if __name__ == "__main__":
    unittest.main()
