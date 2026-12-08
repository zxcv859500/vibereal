#!/usr/bin/env python3
"""Verify every host tool is visible at its recorded path inside scratch Docker."""
from __future__ import annotations

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


def run(argv: list[str], *, input_text: str | None = None) -> str:
    completed = subprocess.run(
        argv,
        check=True,
        capture_output=True,
        text=True,
        input=input_text,
    )
    return completed.stdout.strip()


def main() -> int:
    source = json.loads(Path("/results/source.json").read_text(encoding="utf-8"))
    runtime = source["dockerRuntime"]
    paths = runtime["hostToolPaths"]
    versions = runtime["hostToolVersions"]
    expected = {
        "go": paths["go"],
        "python3": paths["python3"],
        "node": paths["node"],
        "gcc": paths["gcc"],
        "g++": paths["g++"],
        "c++": paths["c++"],
        "git": paths["git"],
    }
    for name, expected_path in expected.items():
        actual_path = shutil.which(name)
        if actual_path is None or os.path.realpath(actual_path) != os.path.realpath(expected_path):
            raise RuntimeError(f"{name} resolved to {actual_path!r}, expected {expected_path!r}")

    if os.path.realpath(os.environ.get("GIT_EXEC_PATH", "")) != os.path.realpath(paths["gitExec"]):
        raise RuntimeError("GIT_EXEC_PATH does not match the mounted Git exec directory")

    go_version = run(["go", "version"])
    if source["dockerGoToolchain"]["version"] not in go_version:
        raise RuntimeError(f"Go version mismatch: {go_version}")
    python_version = run(["python3", "--version"])
    node_version = run(["node", "--version"])
    if python_version != runtime["hostPythonVersion"] or node_version != runtime["hostNodeVersion"]:
        raise RuntimeError(f"Python/Node version mismatch: {python_version}; {node_version}")
    for name in ("gcc", "g++", "c++"):
        version = run([name, "--version"]).splitlines()[0]
        if version != versions[name]:
            raise RuntimeError(f"{name} version mismatch: {version}")
    git_version = run(["git", "--version"])
    if git_version != versions["git"]:
        raise RuntimeError(f"Git version mismatch: {git_version}")

    with tempfile.TemporaryDirectory(prefix="host-tools-smoke-") as temporary:
        directory = Path(temporary)
        c_binary = directory / "c-smoke"
        cpp_binary = directory / "cpp-smoke"
        run(["gcc", "-x", "c", "-o", str(c_binary), "-"], input_text="int main(void) { return 0; }\n")
        run(["g++", "-x", "c++", "-o", str(cpp_binary), "-"], input_text="int main() { return 0; }\n")
        subprocess.run([str(c_binary)], check=True)
        subprocess.run([str(cpp_binary)], check=True)

    checkout_commit = run(["git", "-C", "/input", "rev-parse", "--verify", "HEAD"])
    if checkout_commit != source["commit"]:
        raise RuntimeError(f"read-only source commit mismatch: {checkout_commit}")
    for path in ("/", "/input"):
        if not (os.statvfs(path).f_flag & os.ST_RDONLY):
            raise RuntimeError(f"{path} must be mounted read-only")

    print("PASS host-tool paths, recorded versions, C/C++ compilation, Git source identity, and read-only mounts")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
