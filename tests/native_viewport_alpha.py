"""Compile and run the portable native viewport alpha/order contract."""
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    compiler = next((shutil.which(name) for name in ("clang++", "g++", "c++") if shutil.which(name)), None)
    if compiler is None:
        raise RuntimeError("a C++17 compiler is required for the viewport alpha contract")
    with tempfile.TemporaryDirectory(prefix="vibereal-viewport-alpha-") as temporary:
        executable = Path(temporary) / "native-viewport-alpha"
        subprocess.run(
            [compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror",
             str(ROOT / "tests/native_viewport_alpha.cpp"), "-o", str(executable)],
            check=True, cwd=ROOT,
        )
        subprocess.run([str(executable)], check=True, cwd=ROOT)
    print("PASS: alpha-mode validation, cutoff default, and transparent draw ordering")


if __name__ == "__main__":
    main()
