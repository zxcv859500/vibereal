#!/usr/bin/env python3
"""Unit tests for hash-locked APK index installation."""
from __future__ import annotations

import hashlib
import io
import json
import subprocess
import tempfile
import unittest
from contextlib import redirect_stderr
from pathlib import Path

from install_apk_dependencies import install_dependencies, load_lock


class ApkLockTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temporary = tempfile.TemporaryDirectory()
        self.root = Path(self.temporary.name)
        self.lock_path = self.root / "apk-lock.json"
        self.apk_root = self.root / "apk-root"
        self.index_bytes = b"locked Alpine APKINDEX fixture\n"
        self.calls: list[list[str]] = []
        self.arch = "x86_64"
        self.extra_index = False
        self.lock_path.write_text(
            json.dumps(
                {
                    "schemaVersion": 1,
                    "alpineRelease": "3.24",
                    "repository": "https://dl-cdn.alpinelinux.org/alpine/v3.24/main",
                    "indexes": {"x86_64": {"sha256": hashlib.sha256(self.index_bytes).hexdigest()}},
                    "packages": {"build-base": "0.5-r4", "nodejs": "24.24.0-r0"},
                }
            ),
            encoding="utf-8",
        )

    def tearDown(self) -> None:
        self.temporary.cleanup()

    def fake_run(self, command: list[str], **kwargs: object) -> subprocess.CompletedProcess[str]:
        self.calls.append(command)
        if command == ["apk", "--print-arch"]:
            return subprocess.CompletedProcess(command, 0, self.arch + "\n", "")
        if command == ["apk", "update"]:
            cache = self.apk_root / "var/cache/apk"
            cache.mkdir(parents=True, exist_ok=True)
            (cache / "APKINDEX.repository.tar.gz").write_bytes(self.index_bytes)
            if self.extra_index:
                (cache / "APKINDEX.stale.tar.gz").write_bytes(self.index_bytes)
        if command[:3] == ["apk", "add", "--no-progress"]:
            cache = self.apk_root / "var/cache/apk"
            cache.mkdir(parents=True, exist_ok=True)
            (cache / "downloaded-package.apk").write_bytes(b"cache")
        return subprocess.CompletedProcess(command, 0, "", "")

    def test_installs_only_after_matching_index_hash_and_removes_transient_cache(self) -> None:
        result = install_dependencies(self.lock_path, self.apk_root, self.fake_run)

        self.assertEqual(result["architecture"], "x86_64")
        self.assertEqual(result["indexSha256"], hashlib.sha256(self.index_bytes).hexdigest())
        self.assertEqual(
            self.calls[-1], ["apk", "add", "--no-progress", "build-base=0.5-r4", "nodejs=24.24.0-r0"]
        )
        self.assertEqual(
            (self.apk_root / "etc/apk/repositories").read_text(encoding="utf-8"),
            "https://dl-cdn.alpinelinux.org/alpine/v3.24/main\n",
        )
        self.assertFalse(list((self.apk_root / "var/cache/apk").iterdir()))

    def test_rejects_changed_index_before_install(self) -> None:
        self.index_bytes += b"changed"
        with self.assertRaisesRegex(RuntimeError, "SHA-256 mismatch"):
            install_dependencies(self.lock_path, self.apk_root, self.fake_run)
        self.assertFalse(any(call[:2] == ["apk", "add"] for call in self.calls))

    def test_rejects_additional_repository_index(self) -> None:
        self.extra_index = True
        with self.assertRaisesRegex(RuntimeError, "expected one APK index"):
            install_dependencies(self.lock_path, self.apk_root, self.fake_run)
        self.assertFalse(any(call[:2] == ["apk", "add"] for call in self.calls))

    def test_rejects_unsupported_architecture_before_index_update(self) -> None:
        self.arch = "ppc64le"
        with self.assertRaisesRegex(ValueError, "unsupported Alpine APK architecture"):
            install_dependencies(self.lock_path, self.apk_root, self.fake_run)
        self.assertNotIn(["apk", "update"], self.calls)

    def test_rejects_malformed_lock(self) -> None:
        data = json.loads(self.lock_path.read_text(encoding="utf-8"))
        data["indexes"]["x86_64"]["sha256"] = "short"
        self.lock_path.write_text(json.dumps(data), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "invalid APK index lock"):
            load_lock(self.lock_path)

    def test_repository_lock_covers_supported_architectures_and_packages(self) -> None:
        lock = load_lock(Path(__file__).with_name("alpine-apk-index.lock.json"))
        self.assertEqual(
            set(lock["indexes"]),
            {"aarch64", "armhf", "armv7", "ppc64le", "riscv64", "s390x", "x86", "x86_64"},
        )
        self.assertEqual(
            lock["packages"],
            {"build-base": "0.5-r4", "ca-certificates": "20261020-r0", "nodejs": "24.24.0-r0"},
        )

    def test_rejects_repository_other_than_the_single_main_source(self) -> None:
        data = json.loads(self.lock_path.read_text(encoding="utf-8"))
        data["repository"] = "https://dl-cdn.alpinelinux.org/alpine/v3.24/community"
        self.lock_path.write_text(json.dumps(data), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "single pinned Alpine 3.24 main repository"):
            load_lock(self.lock_path)

    def test_reports_apk_diagnostics_for_update_and_install_failures(self) -> None:
        for failing_command in ("update", "add"):
            with self.subTest(command=failing_command):
                self.calls.clear()
                diagnostics = io.StringIO()

                def failing_run(command: list[str], **kwargs: object) -> subprocess.CompletedProcess[str]:
                    if command == ["apk", "--print-arch"]:
                        return subprocess.CompletedProcess(command, 0, "x86_64\n", "")
                    if command == ["apk", "update"]:
                        cache = self.apk_root / "var/cache/apk"
                        cache.mkdir(parents=True, exist_ok=True)
                        (cache / "APKINDEX.repository.tar.gz").write_bytes(self.index_bytes)
                    if command[:2] == ["apk", failing_command]:
                        raise subprocess.CalledProcessError(
                            2, command, output=f"{failing_command} stdout diagnostic\n", stderr=f"{failing_command} stderr diagnostic\n"
                        )
                    return subprocess.CompletedProcess(command, 0, "", "")

                with redirect_stderr(diagnostics), self.assertRaises(subprocess.CalledProcessError):
                    install_dependencies(self.lock_path, self.apk_root, failing_run)
                self.assertIn(f"{failing_command} stdout diagnostic", diagnostics.getvalue())
                self.assertIn(f"{failing_command} stderr diagnostic", diagnostics.getvalue())


if __name__ == "__main__":
    unittest.main()
