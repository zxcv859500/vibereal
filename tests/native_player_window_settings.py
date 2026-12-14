"""Compile the portable player window-size preference contract."""
from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    compiler = next((shutil.which(name) for name in ("clang++", "g++", "c++") if shutil.which(name)), None)
    c_compiler = next((shutil.which(name) for name in ("cc", "clang", "gcc") if shutil.which(name)), None)
    if compiler is None or c_compiler is None:
        raise RuntimeError("C99 and C++17 compilers are required for the player window settings check")
    with tempfile.TemporaryDirectory(prefix="vibereal-player-window-") as temporary:
        executable = Path(temporary) / "player-window-settings"
        subprocess.run(
            [compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-pedantic-errors",
             str(ROOT / "tests/native_player_window_settings.cpp"), "-o", str(executable)],
            check=True,
            cwd=ROOT,
        )
        subprocess.run([str(executable)], check=True)
        c_executable = Path(temporary) / "player-window-settings-c"
        subprocess.run(
            [c_compiler, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic-errors",
             str(ROOT / "tests/native_player_window_settings_c.c"), "-o", str(c_executable)],
            check=True,
            cwd=ROOT,
        )
        subprocess.run([str(c_executable)], check=True)


if __name__ == "__main__":
    main()
