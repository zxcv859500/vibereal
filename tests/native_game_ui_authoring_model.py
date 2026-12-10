"""Compile and run the portable native Game UI authoring-state model tests."""
from pathlib import Path
import os
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]

def main():
    env = {k: v for k, v in os.environ.items() if not k.endswith("_API_KEY") and not k.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-game-ui-authoring-") as tmp:
        binary = Path(tmp) / "native-game-ui-authoring-test"
        command = ["c++", "-std=c++17", "-O1"]
        if sys.platform == "darwin":
            sdk = subprocess.check_output(["xcrun", "--sdk", "macosx", "--show-sdk-path"], text=True).strip()
            command = ["xcrun", "clang++", "-std=c++17", "-O1", "-isysroot", sdk, "-isystem", sdk + "/usr/include/c++/v1"]
        command += [str(ROOT / "tests/native_game_ui_authoring_windows.cpp"), "-o", str(binary)]
        subprocess.run(command, check=True, cwd=ROOT, env=env)
        subprocess.run([str(binary)], check=True, cwd=ROOT, env=env)

if __name__ == "__main__":
    main()
