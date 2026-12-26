#!/usr/bin/env python3
"""Check the Git index, including forced additions. Never open working files."""
from __future__ import annotations

from pathlib import Path
import subprocess
import sys

MAX_FILE = 256 * 1024
DUPLICATE = 32 * 1024
# This published offline report predates the shared image assets. No growth.
LIMITS = {"docs/14-project-report.html": 2_127_141}
OUTPUTS = (
    "dist/", "reports/", "data/", "core/data/", "core/bin/", "core/internal/api/ui/dist/",
    "web/dist/", "web/test-results/", "web/playwright-report/", "web/blob-report/",
    "android/app/src/main/jnilibs/",
)
CACHE = {
    "node_modules", "__pycache__", "build", ".gradle", ".dart_tool", ".pub-cache", "coverage",
    ".monitor-trash", ".monitor-versions", ".monitor-backups", ".cache", ".venv", "deriveddata",
}
ARTIFACTS = (".log", ".pyc", ".test", ".out", ".exe", ".apk", ".aab", ".ipa", ".dmg", ".msi",
             ".o", ".obj", ".so", ".dll", ".dylib", ".class", ".deb", ".rpm", ".aar",
             ".tar", ".tar.gz", ".tar.xz", ".tgz", ".zip", ".7z", ".db", ".sqlite", ".sqlite3",
             ".pprof", ".blk", ".tmp")


def generated(name: str, size: int) -> bool:
    if name == "core/internal/api/ui/dist/.gitkeep" and not size:
        return False
    path = name.casefold()
    *parents, leaf = path.split("/")
    return (path.startswith(OUTPUTS) or path.endswith(ARTIFACTS)
            or bool(CACHE.intersection(parents)) or leaf.startswith(".monitor-upload-")
            or leaf in {"monitor.yaml", "web-password", ".ds_store", "wal.v1", "checkpoint.v1"})


def index(root: Path):
    def git(*args, data=None):
        return subprocess.run(["git", *args], cwd=root, input=data, stdout=subprocess.PIPE, check=True).stdout

    entries = []
    for row in git("ls-files", "--stage", "-z").split(b"\0"):
        if not row:
            continue
        meta, name = row.split(b"\t", 1)
        mode, oid, stage = meta.split()
        if stage != b"0":
            raise ValueError(f"unmerged index entry: {name!r}")
        if mode != b"160000":  # submodule commits are not local blobs
            entries.append((name.decode("utf-8", "surrogateescape"), oid))
    raw = git("cat-file", "--batch-check=%(objectsize)", data=b"".join(oid + b"\n" for _, oid in entries))
    sizes = raw.splitlines()
    if len(sizes) != len(entries):
        raise ValueError("incomplete Git size listing")
    return [(path, oid, int(n)) for (path, oid), n in zip(entries, sizes)]


def check(entries):
    seen = {}
    for name, oid, size in entries:
        if generated(name, size):
            yield f"{name!r}: generated or local data, keep it out of Git"
        limit = LIMITS.get(name, MAX_FILE)
        if size > limit:
            yield f"{name!r}: {size:,} bytes exceeds {limit:,} bytes"
        if size >= DUPLICATE:
            if oid in seen:
                yield f"{name!r}: duplicate of {seen[oid]!r} ({size:,} bytes)"
            else:
                seen[oid] = name


if __name__ == "__main__":
    try:
        files = index(Path(__file__).resolve().parents[1])
        errors = list(check(files))
    except (OSError, subprocess.CalledProcessError, ValueError) as exc:
        sys.exit(f"Could not inspect Git index: {exc}")
    print(f"Git index: {len(files):,} files, {sum(n for _, _, n in files):,} bytes before compression")
    if errors:
        sys.exit("\n".join(errors + ["See README.md → 体积与存储规范."]))
