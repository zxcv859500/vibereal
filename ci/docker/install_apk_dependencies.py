#!/usr/bin/env python3
"""Install the Docker runner's APK closure from one hash-locked Alpine index."""
from __future__ import annotations

import hashlib
import json
import shutil
import subprocess
import sys
from pathlib import Path
from typing import Callable, Sequence


Runner = Callable[..., subprocess.CompletedProcess[str]]


def load_lock(path: Path) -> dict:
    lock = json.loads(path.read_text(encoding="utf-8"))
    if lock.get("schemaVersion") != 1:
        raise ValueError("unsupported Alpine APK lock schema")
    if lock.get("alpineRelease") != "3.24":
        raise ValueError("APK lock must use the pinned Alpine 3.24 release")
    if lock.get("repository") != "https://dl-cdn.alpinelinux.org/alpine/v3.24/main":
        raise ValueError("APK lock must use the single pinned Alpine 3.24 main repository")
    indexes = lock.get("indexes")
    if not isinstance(indexes, dict) or not indexes:
        raise ValueError("APK lock must contain architecture-specific index hashes")
    for arch, value in indexes.items():
        digest = value.get("sha256") if isinstance(value, dict) else None
        if not isinstance(arch, str) or not isinstance(digest, str) or len(digest) != 64 or any(
            character not in "0123456789abcdef" for character in digest
        ):
            raise ValueError(f"invalid APK index lock for architecture {arch!r}")
    packages = lock.get("packages")
    if not isinstance(packages, dict) or not packages:
        raise ValueError("APK lock must contain exact direct package versions")
    for name, version in packages.items():
        if not isinstance(name, str) or not name or not isinstance(version, str) or not version:
            raise ValueError("APK lock package names and versions must be nonempty strings")
    return lock


def _run(runner: Runner, command: Sequence[str]) -> subprocess.CompletedProcess[str]:
    try:
        return runner(list(command), check=True, capture_output=True, text=True)
    except subprocess.CalledProcessError as error:
        for output in (error.stdout, error.stderr):
            if output:
                if isinstance(output, bytes):
                    output = output.decode(errors="replace")
                sys.stderr.write(output if output.endswith("\n") else output + "\n")
        raise


def install_dependencies(lock_path: Path, root: Path = Path("/"), runner: Runner = subprocess.run) -> dict:
    """Verify apk's sole repository index before installing any package."""
    lock = load_lock(lock_path)
    arch = _run(runner, ["apk", "--print-arch"]).stdout.strip()
    expected = lock["indexes"].get(arch)
    if not isinstance(expected, dict):
        raise ValueError(f"unsupported Alpine APK architecture: {arch}")

    repositories = root / "etc/apk/repositories"
    cache = root / "var/cache/apk"
    repositories.parent.mkdir(parents=True, exist_ok=True)
    cache.mkdir(parents=True, exist_ok=True)
    repositories.write_text(lock["repository"] + "\n", encoding="utf-8")
    for old_cache_entry in cache.iterdir():
        if old_cache_entry.is_dir() and not old_cache_entry.is_symlink():
            shutil.rmtree(old_cache_entry)
        else:
            old_cache_entry.unlink()

    _run(runner, ["apk", "update"])
    indexes = sorted(path for path in cache.glob("APKINDEX.*.tar.gz") if path.is_file())
    if len(indexes) != 1:
        raise RuntimeError(f"expected one APK index from the pinned repository, found {len(indexes)}")
    index_path = indexes[0]
    actual = hashlib.sha256(index_path.read_bytes()).hexdigest()
    if actual != expected["sha256"]:
        raise RuntimeError(
            f"Alpine {lock['alpineRelease']} {arch} APK index SHA-256 mismatch: "
            f"expected {expected['sha256']}, received {actual}; update the reviewed lock explicitly"
        )

    packages = [f"{name}={version}" for name, version in lock["packages"].items()]
    _run(runner, ["apk", "add", "--no-progress", *packages])
    for cache_entry in cache.iterdir():
        if cache_entry.is_dir() and not cache_entry.is_symlink():
            shutil.rmtree(cache_entry)
        else:
            cache_entry.unlink()
    return {
        "architecture": arch,
        "repository": lock["repository"],
        "indexSha256": actual,
        "packages": dict(lock["packages"]),
    }


def main() -> int:
    lock_path = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).with_name("alpine-apk-index.lock.json")
    result = install_dependencies(lock_path)
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
