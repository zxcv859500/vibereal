"""Verify that a native QA artifact was built from the checked-out source tree."""
from __future__ import annotations

import json
from pathlib import Path
import re
import subprocess


_SHA_RE = re.compile(r"^[0-9a-f]{40}$")


def _git_tree(repo_root: Path, commit: str) -> str:
    if not _SHA_RE.fullmatch(commit):
        raise ValueError("artifact and checkout commits must be full lowercase SHA-1 values")
    try:
        result = subprocess.run(
            ["git", "-C", str(repo_root), "rev-parse", "--verify", f"{commit}^{{tree}}"],
            check=True,
            capture_output=True,
            text=True,
        )
    except (OSError, subprocess.CalledProcessError) as error:
        raise ValueError("artifact commit is not available in the local Git history") from error
    tree = result.stdout.strip()
    if not _SHA_RE.fullmatch(tree):
        raise ValueError("Git returned an invalid tree identity")
    return tree


def resolve_artifact_identity(repo_root: Path, checkout_commit: str, manifest_path: Path) -> dict[str, object]:
    """Accept an exact or tree-identical artifact commit present in local history."""
    manifest = json.loads(Path(manifest_path).read_text(encoding="utf-8"))
    artifact_commit = manifest.get("commit") if isinstance(manifest, dict) else None
    if not isinstance(artifact_commit, str) or not _SHA_RE.fullmatch(artifact_commit):
        raise ValueError("native QA bundle manifest has no full source commit SHA")
    checkout_tree = _git_tree(Path(repo_root), checkout_commit)
    artifact_tree = _git_tree(Path(repo_root), artifact_commit)
    if checkout_tree != artifact_tree:
        raise ValueError("native QA artifact source tree differs from the checkout")
    return {
        "checkoutCommit": checkout_commit,
        "artifactCommit": artifact_commit,
        "checkoutTree": checkout_tree,
        "artifactTree": artifact_tree,
        "treeMatches": True,
    }


def validate_artifact_identity(identity: object, checkout_commit: str, artifact_commit: str) -> dict[str, object]:
    """Validate the host-resolved identity passed into the isolated container."""
    if not _SHA_RE.fullmatch(checkout_commit) or not _SHA_RE.fullmatch(artifact_commit):
        raise ValueError("artifact and checkout commits must be full lowercase SHA-1 values")
    if not isinstance(identity, dict):
        raise ValueError("native QA artifact tree identity was not recorded by the host runner")
    if identity.get("checkoutCommit") != checkout_commit or identity.get("artifactCommit") != artifact_commit:
        raise ValueError("native QA artifact identity does not match the requested commits")
    checkout_tree = identity.get("checkoutTree")
    artifact_tree = identity.get("artifactTree")
    if (
        identity.get("treeMatches") is not True
        or not isinstance(checkout_tree, str)
        or not _SHA_RE.fullmatch(checkout_tree)
        or artifact_tree != checkout_tree
    ):
        raise ValueError("native QA artifact does not have a verified matching source tree")
    return identity
