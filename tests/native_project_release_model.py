"""Compile the shared AppKit/Win32 project release draft protocol model."""
from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    compiler = next((shutil.which(name) for name in ("clang++", "g++", "c++") if shutil.which(name)), None)
    if compiler is None:
        raise RuntimeError("C++17 compiler is required for the project release model check")
    with tempfile.TemporaryDirectory(prefix="vibereal-project-release-") as temporary:
        executable = Path(temporary) / "project-release-model"
        subprocess.run(
            [compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-pedantic-errors",
             str(ROOT / "tests/native_project_release.cpp"), "-o", str(executable)],
            check=True,
            cwd=ROOT,
        )
        subprocess.run([str(executable)], check=True)


if __name__ == "__main__":
    main()
