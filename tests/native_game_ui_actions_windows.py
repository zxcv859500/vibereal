"""Compile and run the portable Windows Game UI action model tests."""
from pathlib import Path
import os
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]

def main():
    env = {k: v for k, v in os.environ.items() if not k.endswith("_API_KEY") and not k.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-game-ui-actions-") as tmp:
        binary = Path(tmp) / "native-game-ui-actions-test"
        sources = [
            ROOT / "tests/native_game_ui_actions_windows.cpp",
            ROOT / "native/desktop/windows/game_ui_action_model.cpp",
            ROOT / "native/desktop/windows/behavior_validation.cpp",
        ]
        command = ["c++", "-std=c++17", "-O1", *(str(path) for path in sources), "-o", str(binary)]
        subprocess.run(command, check=True, cwd=ROOT, env=env)
        subprocess.run([str(binary)], check=True, cwd=ROOT, env=env)

if __name__ == "__main__":
    main()
