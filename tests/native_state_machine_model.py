"""Exercise the portable graph authoring model used by the native editor."""
from pathlib import Path
import os
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def main():
    env = {key: value for key, value in os.environ.items()
           if not key.endswith("_API_KEY") and not key.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-fsm-model-") as temporary:
        binary = Path(temporary) / "native_state_machine_model"
        subprocess.run([
            "c++", "-std=c++17", "-O0",
            str(ROOT / "tests/native_state_machine_model.cpp"), "-o", str(binary),
        ], cwd=ROOT, env=env, check=True)
        subprocess.run([str(binary)], cwd=ROOT, env=env, check=True)
    print("PASS: portable state graph authoring model")


if __name__ == "__main__":
    main()
