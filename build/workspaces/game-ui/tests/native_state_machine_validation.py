"""Run the Windows production state-machine validator on CPU and check macOS wiring."""
from pathlib import Path
import os
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def main():
    windows = (ROOT / "native/desktop/windows/behavior_validation.cpp").read_text()
    macos = (ROOT / "native/desktop/macos/BehaviorValidation.m").read_text()
    if "if(logic.contains(\"stateMachines\"))validateStateMachines(logic.at(\"stateMachines\"),c,logic.at(\"rules\").size());" not in windows:
        raise AssertionError("Windows native logic validation does not inspect state machines")
    for marker in (
        "stateMachinesError(logic[@\"stateMachines\"]",
        "상태 계층은 8단계까지입니다.",
        "상태 변수 선택지는 leaf 상태 ID와 정확히 일치해야 합니다.",
        "floor(priorityValue)!=priorityValue",
        "상태 머신 전개 후 규칙은 128개까지입니다.",
    ):
        if marker not in macos:
            raise AssertionError(f"macOS state-machine validator is missing: {marker}")

    env = {key: value for key, value in os.environ.items()
           if not key.endswith("_API_KEY") and not key.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-fsm-validator-") as temporary:
        binary = Path(temporary) / "native_state_machine_validation"
        subprocess.run([
            "c++", "-std=c++17", "-O0",
            str(ROOT / "tests/native_state_machine_validation.cpp"),
            str(ROOT / "native/desktop/windows/behavior_validation.cpp"),
            "-o", str(binary),
        ], cwd=ROOT, env=env, check=True)
        subprocess.run([str(binary)], cwd=ROOT, env=env, check=True)
    print("PASS: Windows production graph validation and macOS validator source wiring")


if __name__ == "__main__":
    main()
