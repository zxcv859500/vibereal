"""Compile and run the shared native savegame slot model checks."""
from pathlib import Path
import os
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def verify_recovery_ui_wiring():
    mac = (ROOT / "native/desktop/macos/SavegameSlotsEditor.mm").read_text(encoding="utf-8")
    windows = (ROOT / "native/desktop/windows/savegame_slots_dialog.cpp").read_text(encoding="utf-8")
    mac_build = (ROOT / "tools/build_macos_desktop.py").read_text(encoding="utf-8")
    windows_build = (ROOT / "tools/build_windows_desktop.py").read_text(encoding="utf-8")
    checks = [
        'item.status=="corrupt"?@"손상됨"' in mac,
        '"이전 정상 저장본을 복구할 수 있습니다."' in mac,
        '_recover.enabled=item&&_model.canRecover(id);' in mac,
        'if(slot.status=="corrupt")return "손상됨";' in windows,
        'slot&&model.canRecover(id)' in windows,
        '"SavegameSlotsEditor.mm"' in mac_build,
        '"savegame_slots_dialog.cpp"' in windows_build,
    ]
    if not all(checks):
        raise AssertionError(f"native recovery UI source wiring failed: {checks}")
    print(f"PASS {len(checks)} native corruption recovery UI source wiring checks")


def main():
    env = {key: value for key, value in os.environ.items()
           if not key.endswith("_API_KEY") and not key.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-save-slots-") as temporary:
        binary = Path(temporary) / "native_savegame_slots_model"
        subprocess.run(["c++", "-std=c++17", "-O0", str(ROOT / "tests/native_savegame_slots_model.cpp"),
                        "-o", str(binary)], cwd=ROOT, env=env, check=True)
        subprocess.run([str(binary)], cwd=ROOT, env=env, check=True)
    verify_recovery_ui_wiring()


if __name__ == "__main__":
    main()
