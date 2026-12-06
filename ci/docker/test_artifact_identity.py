#!/usr/bin/env python3
"""Focused tests for same-tree native artifact identity checks."""
from __future__ import annotations

import json
from pathlib import Path
import subprocess
import tempfile
import unittest

from artifact_identity import resolve_artifact_identity, validate_artifact_identity


class ArtifactIdentityTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temporary = tempfile.TemporaryDirectory()
        self.root = Path(self.temporary.name)
        subprocess.run(["git", "init", "-q", str(self.root)], check=True)
        subprocess.run(["git", "-C", str(self.root), "config", "user.name", "CI Test"], check=True)
        subprocess.run(["git", "-C", str(self.root), "config", "user.email", "ci@example.invalid"], check=True)
        (self.root / "source.txt").write_text("same source\n", encoding="utf-8")
        subprocess.run(["git", "-C", str(self.root), "add", "source.txt"], check=True)
        subprocess.run(["git", "-C", str(self.root), "commit", "-qm", "base"], check=True)
        self.artifact_commit = subprocess.run(
            ["git", "-C", str(self.root), "rev-parse", "HEAD"], check=True, capture_output=True, text=True
        ).stdout.strip()
        subprocess.run(["git", "-C", str(self.root), "commit", "--allow-empty", "-qm", "merge commit"], check=True)
        self.checkout_commit = subprocess.run(
            ["git", "-C", str(self.root), "rev-parse", "HEAD"], check=True, capture_output=True, text=True
        ).stdout.strip()
        self.manifest = self.root / "bundle-manifest.json"
        self.manifest.write_text(json.dumps({"commit": self.artifact_commit}), encoding="utf-8")

    def tearDown(self) -> None:
        self.temporary.cleanup()

    def test_accepts_a_tree_identical_artifact_commit(self) -> None:
        identity = resolve_artifact_identity(self.root, self.checkout_commit, self.manifest)
        self.assertNotEqual(identity["checkoutCommit"], identity["artifactCommit"])
        self.assertEqual(identity["checkoutTree"], identity["artifactTree"])
        self.assertTrue(identity["treeMatches"])
        self.assertIs(validate_artifact_identity(identity, self.checkout_commit, self.artifact_commit), identity)

    def test_rejects_an_artifact_from_a_different_tree(self) -> None:
        (self.root / "source.txt").write_text("changed source\n", encoding="utf-8")
        subprocess.run(["git", "-C", str(self.root), "add", "source.txt"], check=True)
        subprocess.run(["git", "-C", str(self.root), "commit", "-qm", "changed"], check=True)
        changed_commit = subprocess.run(
            ["git", "-C", str(self.root), "rev-parse", "HEAD"], check=True, capture_output=True, text=True
        ).stdout.strip()
        with self.assertRaisesRegex(ValueError, "source tree differs"):
            resolve_artifact_identity(self.root, changed_commit, self.manifest)

    def test_rejects_a_modified_host_identity_record(self) -> None:
        identity = resolve_artifact_identity(self.root, self.checkout_commit, self.manifest)
        identity["artifactTree"] = "0" * 40
        with self.assertRaisesRegex(ValueError, "verified matching source tree"):
            validate_artifact_identity(identity, self.checkout_commit, self.artifact_commit)


if __name__ == "__main__":
    unittest.main()
